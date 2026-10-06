package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func testPassword(t *testing.T) string {
	t.Helper()
	var data [24]byte
	if _, err := rand.Read(data[:]); err != nil {
		t.Fatal("random password generation failed")
	}
	return hex.EncodeToString(data[:])
}

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s.cost = bcrypt.MinCost
	t.Cleanup(s.Close)
	return s
}

func TestOwnerPersistenceAndPrivateStorage(t *testing.T) {
	s := testStore(t)
	password := testPassword(t)
	owner, err := s.CreateOwner(DefaultOwnerEmail, password)
	if err != nil || owner.Email != DefaultOwnerEmail || owner.Role != SuperAdminRole || !owner.ProtectedOwner || owner.Status != Enabled {
		t.Fatal("owner not configured correctly", err)
	}
	path := filepath.Join(s.dir, "global-browser.sqlite")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), password) {
		t.Fatal("plaintext password persisted")
	}
	for path, mode := range map[string]os.FileMode{s.dir: 0700, path: 0600, filepath.Join(s.dir, "accounts.lock"): 0600} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("storage permissions are not private")
		}
	}
	var hash []byte
	if s.sql.QueryRow("SELECT password_hash FROM users WHERE id=?", owner.ID).Scan(&hash) != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		t.Fatal("password not hashed correctly")
	}
	token, _, err := s.Login(strings.ToUpper(DefaultOwnerEmail), password)
	if err != nil {
		t.Fatal("normalized login failed", err)
	}
	public, _ := json.Marshal(owner)
	if strings.Contains(string(public), password) || strings.Contains(string(public), "password_hash") {
		t.Fatal("public user leaked a secret")
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), token) {
		t.Fatal("login token persisted")
	}
	other, err := Open(s.dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.cost = bcrypt.MinCost
	if _, err := other.CreateUser(owner, "second@example.com", testPassword(t), UserRole); err != nil {
		t.Fatal(err)
	}
	users, err := s.List(owner)
	if err != nil || len(users) != 2 {
		t.Fatal("concurrent store update lost", err)
	}
	if _, err := other.Authenticate(token); !errors.Is(err, ErrCredentials) {
		t.Fatal("login survived store restart")
	}
	if _, err := s.CreateOwner("different@example.com", testPassword(t)); !errors.Is(err, ErrForbidden) {
		t.Fatal("protected owner was replaced")
	}
}

func TestRolesRevocationAndOwnerProtection(t *testing.T) {
	s := testStore(t)
	ownerPassword := testPassword(t)
	owner, err := s.CreateOwner(DefaultOwnerEmail, ownerPassword)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := s.CreateUser(owner, "admin@example.com", testPassword(t), AdminRole)
	if err != nil {
		t.Fatal(err)
	}
	userPassword := testPassword(t)
	user, err := s.CreateUser(admin, "user@example.com", userPassword, UserRole)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(user); !errors.Is(err, ErrForbidden) {
		t.Fatal("normal user listed accounts")
	}
	for _, role := range []string{AdminRole, SuperAdminRole, "invalid"} {
		if _, err := s.CreateUser(admin, "escalation@example.com", testPassword(t), role); !errors.Is(err, ErrForbidden) {
			t.Fatal("administrator escalated authority")
		}
	}
	if _, err := s.CreateUser(owner, user.Email, testPassword(t), UserRole); !errors.Is(err, ErrExists) {
		t.Fatal("duplicate email allowed")
	}
	for _, actor := range []User{owner, admin, user} {
		if _, err := s.Update(actor, owner.ID, UserRole, Disabled); !errors.Is(err, ErrForbidden) {
			t.Fatal("owner protection failed")
		}
	}
	if _, err := s.Update(admin, admin.ID, UserRole, ""); !errors.Is(err, ErrForbidden) {
		t.Fatal("administrator changed self")
	}
	token, _, err := s.Login(user.Email, userPassword)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(admin, user.ID, "", Disabled); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Context.Done():
	default:
		t.Fatal("disabled user's login still active")
	}
	if _, err := s.Authenticate(token); !errors.Is(err, ErrCredentials) {
		t.Fatal("revoked login accepted")
	}
	if _, _, err := s.Login(user.Email, userPassword); !errors.Is(err, ErrCredentials) {
		t.Fatal("disabled user logged in")
	}
	if _, err := s.Update(owner, user.ID, AdminRole, Enabled); err != nil {
		t.Fatal("owner cannot promote/enable user", err)
	}
	if _, err := s.Update(admin, user.ID, "", Disabled); !errors.Is(err, ErrForbidden) {
		t.Fatal("administrator changed another administrator")
	}
	if _, err := s.Update(owner, admin.ID, UserRole, ""); err != nil {
		t.Fatal(err)
	}
	// The old administrator value must no longer authorize an operation.
	if _, err := s.List(admin); !errors.Is(err, ErrForbidden) {
		t.Fatal("stale administrator listed users")
	}
	if _, err := s.CreateUser(admin, "late@example.com", testPassword(t), UserRole); !errors.Is(err, ErrForbidden) {
		t.Fatal("stale administrator created user")
	}
	if _, err := s.Update(admin, user.ID, "", Disabled); !errors.Is(err, ErrForbidden) {
		t.Fatal("stale administrator changed user")
	}
	if err := s.RecordSession(user.ID); err != nil {
		t.Fatal(err)
	}
	users, _ := s.List(owner)
	for _, u := range users {
		if u.ID == user.ID && u.TotalSessions != 1 {
			t.Fatal("session count not recorded")
		}
	}
}

func TestLoginLogoutExpiryAndOwnerRotation(t *testing.T) {
	s := testStore(t)
	password := testPassword(t)
	if _, err := s.CreateOwner(DefaultOwnerEmail, password); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{DefaultOwnerEmail, "missing@example.com", "invalid"} {
		if _, _, err := s.Login(email, testPassword(t)); !errors.Is(err, ErrCredentials) {
			t.Fatal("incorrect login accepted")
		}
	}
	if _, err := s.Authenticate("invalid"); !errors.Is(err, ErrCredentials) {
		t.Fatal("invalid token accepted")
	}
	token, user, err := s.Login(DefaultOwnerEmail, password)
	if err != nil || user.LastLogin == nil {
		t.Fatal("login metadata missing", err)
	}
	p, _ := s.Authenticate(token)
	s.Logout(token)
	select {
	case <-p.Context.Done():
	default:
		t.Fatal("logout did not cancel login")
	}
	if _, err := s.Authenticate(token); !errors.Is(err, ErrCredentials) {
		t.Fatal("logged-out token accepted")
	}
	token, _, _ = s.Login(DefaultOwnerEmail, password)
	p, _ = s.Authenticate(token)
	newPassword := testPassword(t)
	if _, err := s.CreateOwner(DefaultOwnerEmail, newPassword); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Context.Done():
	default:
		t.Fatal("owner rotation did not revoke login")
	}
	if _, _, err := s.Login(DefaultOwnerEmail, password); !errors.Is(err, ErrCredentials) {
		t.Fatal("old owner password accepted")
	}
	s.timeout = 20 * time.Millisecond
	token, _, err = s.Login(DefaultOwnerEmail, newPassword)
	if err != nil {
		t.Fatal(err)
	}
	p, err = s.Authenticate(token)
	if err == nil {
		select {
		case <-p.Context.Done():
		case <-time.After(time.Second):
			t.Fatal("login did not expire")
		}
	} else if !errors.Is(err, ErrCredentials) {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(token); !errors.Is(err, ErrCredentials) {
		t.Fatal("expired token accepted")
	}
}

func TestPasswordUTF8ByteLimits(t *testing.T) {
	for _, size := range []int{6, 11, 12, 72} {
		password := testPassword(t)[:1] + strings.Repeat("x", size-1)
		hash, err := hashPassword(password, bcrypt.MinCost)
		if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
			t.Fatalf("valid %d-byte password rejected", size)
		}
	}
	for _, count := range []int{3, 36} {
		password := strings.Repeat("\u00e9", count)
		hash, err := hashPassword(password, bcrypt.MinCost)
		if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
			t.Fatalf("valid %d-byte UTF-8 password rejected", len(password))
		}
	}
	for _, password := range []string{"", strings.Repeat("x", 5), strings.Repeat("x", 73), strings.Repeat("\u00e9", 2), strings.Repeat("\u00e9", 37)} {
		if _, err := hashPassword(password, bcrypt.MinCost); !errors.Is(err, ErrInput) {
			t.Fatalf("invalid %d-byte password accepted", len(password))
		}
	}
}

func TestStorageFailsClosed(t *testing.T) {
	s := testStore(t)
	for _, password := range []string{"", strings.Repeat("x", 5), strings.Repeat("x", 73)} {
		if _, err := s.CreateOwner(DefaultOwnerEmail, password); !errors.Is(err, ErrInput) {
			t.Fatal("invalid password length accepted")
		}
	}
	path := filepath.Join(s.dir, "global-browser.sqlite")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(DefaultOwnerEmail, testPassword(t)); !errors.Is(err, ErrStorage) {
		t.Fatal("public database accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		contents string
		mode     os.FileMode
	}{{`{"users":[]} {}`, 0600}, {`{"users":[]}`, 0644}} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "accounts.json"), []byte(fixture.contents), fixture.mode); err != nil {
			t.Fatal(err)
		}
		if other, err := Open(dir, time.Minute); err == nil {
			other.Close()
			t.Fatal("corrupt or public legacy database imported")
		}
	}
	link := filepath.Join(t.TempDir(), "linked-data")
	if err := os.Symlink(s.dir, link); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(link, time.Minute); err == nil {
		store.Close()
		t.Fatal("symlink storage accepted")
	}
}
