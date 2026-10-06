// Package accounts stores private account records and ephemeral login sessions.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/mail"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	UserRole          = "USER"
	AdminRole         = "ADMIN"
	SuperAdminRole    = "SUPER_ADMIN"
	Enabled           = "ENABLED"
	Disabled          = "DISABLED"
	Suspended         = "SUSPENDED"
	DefaultOwnerEmail = "emmanlemichel2019@gmail.com"
)

var (
	ErrCredentials = errors.New("email or password is incorrect")
	ErrForbidden   = errors.New("this account change is not permitted")
	ErrInput       = errors.New("use a valid email and a password between 6 and 72 UTF-8 bytes")
	ErrExists      = errors.New("an account with this email already exists")
	ErrStorage     = errors.New("account storage is unavailable")
)

// User is the only account representation returned to clients. It has no secrets.
type User struct {
	ID             string     `json:"id"`
	Email          string     `json:"email"`
	Role           string     `json:"role"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	LastLogin      *time.Time `json:"last_login,omitempty"`
	TotalSessions  uint64     `json:"total_sessions"`
	ProtectedOwner bool       `json:"protected_owner"`
	UpdatedAt      time.Time  `json:"updated_at"`
	FreeStartedAt  *time.Time `json:"free_started_at,omitempty"`
	FreeExpiresAt  *time.Time `json:"free_expires_at,omitempty"`
	Complimentary  bool       `json:"complimentary"`
}

func (u User) IsAdmin() bool { return u.Role == AdminRole || u.Role == SuperAdminRole }

type record struct {
	User
	PasswordHash []byte `json:"password_hash"`
	AuthVersion  uint64 `json:"auth_version"`
}
type database struct {
	Users []record `json:"users"`
	tx    *sql.Tx
}
type login struct {
	userID  string
	version uint64
	ctx     context.Context
	cancel  context.CancelFunc
}
type Principal struct {
	User    User
	Context context.Context
}
type Store struct {
	mu      sync.Mutex
	sql     *sql.DB
	dir     string
	ctx     context.Context
	cancel  context.CancelFunc
	timeout time.Duration
	cost    int
	dummy   []byte
	logins  map[[32]byte]login
}

// Open creates private runtime storage; it never creates an owner/password.
func Open(dir string, timeout time.Duration) (*Store, error) {
	if timeout <= 0 || timeout > 7*24*time.Hour || dir == "" {
		return nil, ErrInput
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, ErrStorage
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrStorage
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return nil, ErrStorage
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Store{dir: dir, ctx: ctx, cancel: cancel, timeout: timeout, cost: 12, logins: make(map[[32]byte]login)}
	seed, err := randomHex(32)
	if err == nil {
		s.dummy, err = bcrypt.GenerateFromPassword([]byte(seed), s.cost)
	}
	if err != nil {
		cancel()
		return nil, ErrStorage
	}
	if err = s.openDatabase(); err != nil {
		if s.sql != nil {
			s.sql.Close()
		}
		cancel()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel()
	if s.sql != nil {
		s.sql.Close()
	}
	for key, l := range s.logins {
		l.cancel()
		delete(s.logins, key)
	}
}
func (s *Store) Timeout() time.Duration { return s.timeout }
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(email)
	if err != nil || len(email) > 254 || a.Address != email || a.Name != "" {
		return "", ErrInput
	}
	return email, nil
}
func hashPassword(password string, cost int) ([]byte, error) {
	if len(password) < 6 || len(password) > 72 {
		return nil, ErrInput
	}
	return bcrypt.GenerateFromPassword([]byte(password), cost)
}
func randomHex(n int) (string, error) {
	data := make([]byte, n)
	_, err := rand.Read(data)
	return hex.EncodeToString(data), err
}

func (s *Store) CreateOwner(email, password string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	hash, err := hashPassword(password, s.cost)
	if err != nil {
		return User{}, err
	}
	var result User
	err = s.withDB(true, func(db *database) error {
		for _, u := range db.Users {
			if u.ProtectedOwner && u.Email != email {
				return ErrForbidden
			}
		}
		for i := range db.Users {
			u := &db.Users[i]
			if u.Email == email {
				u.PasswordHash = hash
				u.AuthVersion++
				u.Role = SuperAdminRole
				u.Status = Enabled
				u.ProtectedOwner = true
				u.UpdatedAt = time.Now().UTC()
				result = u.User
				s.revokeUser(u.ID)
				return nil
			}
		}
		if len(db.Users) >= 10000 {
			return ErrStorage
		}
		id, e := randomHex(16)
		if e != nil {
			return ErrStorage
		}
		u := record{User: User{ID: id, Email: email, Role: SuperAdminRole, Status: Enabled, ProtectedOwner: true, CreatedAt: time.Now().UTC()}, PasswordHash: hash, AuthVersion: 1}
		u.UpdatedAt = u.CreatedAt
		db.Users = append(db.Users, u)
		result = u.User
		return nil
	})
	return result, err
}
func (s *Store) Login(email, password string) (string, User, error) {
	normalized, _ := NormalizeEmail(email)
	var user User
	var token string
	err := s.withDB(true, func(db *database) error {
		var found *record
		for i := range db.Users {
			if db.Users[i].Email == normalized {
				found = &db.Users[i]
				break
			}
		}
		hash := s.dummy
		if found != nil {
			hash = found.PasswordHash
		}
		valid := len(password) > 0 && len(password) <= 72
		// Unknown and disabled users receive the same response and bcrypt work.
		compare := bcrypt.CompareHashAndPassword(hash, []byte(password))
		if !valid || compare != nil || found == nil || found.Status == Disabled {
			return ErrCredentials
		}
		for key, l := range s.logins {
			if l.ctx.Err() != nil {
				l.cancel()
				delete(s.logins, key)
			}
		}
		if len(s.logins) >= 4096 {
			return ErrStorage
		}
		raw, e := randomHex(32)
		if e != nil {
			return ErrStorage
		}
		token = raw
		now := time.Now().UTC()
		found.LastLogin = &now
		found.UpdatedAt = now
		user = found.User
		ctx, cancel := context.WithTimeout(s.ctx, s.timeout)
		s.logins[sha256.Sum256([]byte(token))] = login{userID: found.ID, version: found.AuthVersion, ctx: ctx, cancel: cancel}
		return nil
	})
	if err != nil {
		if token != "" {
			s.Logout(token)
		}
		return "", User{}, err
	}
	return token, user, nil
}
func (s *Store) Authenticate(token string) (Principal, error) {
	if len(token) != 64 {
		return Principal{}, ErrCredentials
	}
	key := sha256.Sum256([]byte(token))
	var p Principal
	err := s.withDB(false, func(db *database) error {
		l, ok := s.logins[key]
		if !ok || l.ctx.Err() != nil {
			if ok {
				l.cancel()
				delete(s.logins, key)
			}
			return ErrCredentials
		}
		for _, u := range db.Users {
			if u.ID == l.userID && u.Status != Disabled && u.AuthVersion == l.version {
				p = Principal{u.User, l.ctx}
				return nil
			}
		}
		l.cancel()
		delete(s.logins, key)
		return ErrCredentials
	})
	return p, err
}
func (s *Store) Logout(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := sha256.Sum256([]byte(token))
	if l, ok := s.logins[key]; ok {
		l.cancel()
		delete(s.logins, key)
	}
}
func (s *Store) revokeUser(id string) {
	for key, l := range s.logins {
		if l.userID == id {
			l.cancel()
			delete(s.logins, key)
		}
	}
}

// Recheck authority under the database lock. A request may have authenticated
// before another administrator disabled or demoted its account.
func adminActor(db *database, actor User) (User, error) {
	for _, u := range db.Users {
		if u.ID == actor.ID && u.Status == Enabled && u.IsAdmin() {
			return u.User, nil
		}
	}
	return User{}, ErrForbidden
}

func (s *Store) List(actor User) ([]User, error) {
	var users []User
	err := s.withDB(false, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		for _, u := range db.Users {
			users = append(users, u.User)
		}
		return nil
	})
	sort.Slice(users, func(i, j int) bool { return users[i].Email < users[j].Email })
	return users, err
}
func (s *Store) CreateUser(actor User, email, password, role string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if !actor.IsAdmin() || (role != UserRole && role != AdminRole) || (actor.Role == AdminRole && role != UserRole) {
		return User{}, ErrForbidden
	}
	hash, err := hashPassword(password, s.cost)
	if err != nil {
		return User{}, err
	}
	var result User
	err = s.withDB(true, func(db *database) error {
		current, err := adminActor(db, actor)
		if err != nil || (current.Role == AdminRole && role != UserRole) {
			return ErrForbidden
		}
		for _, u := range db.Users {
			if u.Email == email {
				return ErrExists
			}
		}
		if len(db.Users) >= 10000 {
			return ErrStorage
		}
		id, e := randomHex(16)
		if e != nil {
			return ErrStorage
		}
		u := record{User: User{ID: id, Email: email, Role: role, Status: Enabled, CreatedAt: time.Now().UTC()}, PasswordHash: hash, AuthVersion: 1}
		u.UpdatedAt = u.CreatedAt
		if err := initializeFree(db, &u.User, u.CreatedAt); err != nil {
			return err
		}
		db.Users = append(db.Users, u)
		if err := audit(db, actor.ID, "USER_CREATED", u.ID, nil, u.User); err != nil {
			return err
		}
		result = u.User
		return nil
	})
	return result, err
}
func (s *Store) Update(actor User, id, role, status string) (User, error) {
	var result User
	err := s.withDB(true, func(db *database) error {
		current, err := adminActor(db, actor)
		if err != nil {
			return err
		}
		actor = current
		for i := range db.Users {
			u := &db.Users[i]
			if u.ID != id {
				continue
			}
			if u.ProtectedOwner || u.Role == SuperAdminRole || u.ID == actor.ID || (actor.Role == AdminRole && u.Role != UserRole) {
				return ErrForbidden
			}
			old := u.User
			if role != "" {
				if (role != UserRole && role != AdminRole) || (actor.Role == AdminRole && role != UserRole) {
					return ErrForbidden
				}
				u.Role = role
			}
			if status != "" {
				if status != Enabled && status != Disabled && status != Suspended {
					return ErrInput
				}
				u.Status = status
			}
			u.UpdatedAt = time.Now().UTC()
			u.AuthVersion++
			s.revokeUser(u.ID)
			action := "USER_UPDATED"
			if status == Suspended {
				action = "USER_SUSPENDED"
			} else if status == Enabled {
				action = "USER_RESTORED"
			}
			if err := audit(db, actor.ID, action, id, old, u.User); err != nil {
				return err
			}
			if status == Suspended || status == Enabled {
				typ := "ACCOUNT_SUSPENDED"
				message := "Your account has been suspended. Contact an administrator."
				if status == Enabled {
					typ = "ACCOUNT_RESTORED"
					message = "Your account has been restored."
				}
				if err := notify(db, id, typ, message, "account:"+id+":"+stamp(u.UpdatedAt)); err != nil {
					return err
				}
			}
			result = u.User
			return nil
		}
		return ErrForbidden
	})
	return result, err
}
func (s *Store) RecordSession(id string) error {
	return s.withDB(true, func(db *database) error {
		for i := range db.Users {
			if db.Users[i].ID == id {
				db.Users[i].TotalSessions++
				return nil
			}
		}
		return ErrForbidden
	})
}
