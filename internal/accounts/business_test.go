package accounts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func businessStore(t *testing.T) (*Store, User) {
	t.Helper()
	s := testStore(t)
	owner, err := s.CreateOwner(DefaultOwnerEmail, testPassword(t))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FreeModeEnabled = true
	settings.FreeAccessDays = 7
	if _, err = s.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	return s, owner
}
func signupUser(t *testing.T, s *Store, email string) (User, string) {
	t.Helper()
	password := testPassword(t)
	user, err := s.Signup(email, password, password)
	if err != nil {
		t.Fatal(err)
	}
	return user, password
}
func testPlan(t *testing.T, s *Store, owner User) Plan {
	t.Helper()
	p, err := s.SavePlan(owner, "", Plan{Name: "Weekly", Description: "Test limits", DurationDays: 7, BillingPeriod: "WEEKLY", Enabled: true, NGNPrice: 200000, USDPrice: 350, DailySessions: 5, SessionMinutes: 20, ConcurrentSessions: 2})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func setFreeExpiry(t *testing.T, s *Store, id string, at time.Time) {
	t.Helper()
	if err := s.withDB(true, func(db *database) error {
		for i := range db.Users {
			if db.Users[i].ID == id {
				db.Users[i].FreeExpiresAt = &at
				return nil
			}
		}
		return ErrForbidden
	}); err != nil {
		t.Fatal(err)
	}
}
func TestSignupConfiguredPeriodAndExpiryLogin(t *testing.T) {
	s, owner := businessStore(t)
	user, password := signupUser(t, s, "  Mixed@Example.com  ")
	if user.Email != "mixed@example.com" || user.Role != UserRole || user.Status != Enabled || user.FreeStartedAt == nil || user.FreeExpiresAt == nil || user.FreeExpiresAt.Sub(*user.FreeStartedAt) != 7*24*time.Hour {
		t.Fatal("signup did not apply configured access", user)
	}
	if _, err := s.Signup("MIXED@example.com", password, password); !errors.Is(err, ErrExists) {
		t.Fatal("duplicate normalized signup accepted", err)
	}
	for _, input := range []struct{ password, confirm string }{{"short", "short"}, {password, "different"}, {strings.Repeat("é", 37), strings.Repeat("é", 37)}} {
		if _, err := s.Signup("invalid@example.com", input.password, input.confirm); !errors.Is(err, ErrSignupPassword) {
			t.Fatal("invalid signup password accepted", err)
		}
	}
	settings, _ := s.Settings()
	settings.FreeAccessDays = 2
	if _, err := s.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	account, err := s.Account(user.ID)
	if err != nil || !account.User.FreeExpiresAt.Equal(*user.FreeExpiresAt) {
		t.Fatal("settings rewrote existing expiry", err)
	}
	another, _ := signupUser(t, s, "another@example.com")
	if another.FreeExpiresAt.Sub(*another.FreeStartedAt) != 2*24*time.Hour {
		t.Fatal("new configuration was ignored")
	}
	setFreeExpiry(t, s, user.ID, time.Now().Add(-time.Hour))
	if _, _, err := s.Login(user.Email, password); err != nil {
		t.Fatal("expired user could not log in", err)
	}
	if _, err := s.Reserve(user.ID); !errors.Is(err, ErrAccess) {
		t.Fatal("expired user received browser access", err)
	}
	if err := s.ChangeAccess(owner, user.ID, AccessChange{Kind: "FREE", Days: 4}); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Reserve(user.ID); err != nil {
		t.Fatal("extension did not restore access", err)
	} else {
		s.CancelReservation(r.ID)
	}
	settings.FreeModeEnabled = false
	if _, err := s.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	noFree, _ := signupUser(t, s, "disabled-free@example.com")
	if noFree.FreeExpiresAt != nil {
		t.Fatal("disabled free mode granted trial")
	}
	if err := s.ChangeAccess(owner, noFree.ID, AccessChange{Kind: "FREE", Days: 2, Complimentary: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve(noFree.ID); err != nil {
		t.Fatal("complimentary access failed with free mode disabled", err)
	}
}
func TestUsageAtomicLimitsAndRestartPersistence(t *testing.T) {
	s, _ := businessStore(t)
	user, _ := signupUser(t, s, "quota@example.com")
	var wg sync.WaitGroup
	var mu sync.Mutex
	reservations := []Reservation{}
	for range 12 {
		wg.Go(func() {
			r, err := s.Reserve(user.ID)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				reservations = append(reservations, r)
			} else if !errors.Is(err, ErrConcurrentLimit) {
				t.Errorf("unexpected concurrent error: %v", err)
			}
		})
	}
	wg.Wait()
	if len(reservations) != 1 {
		t.Fatal("parallel requests bypassed concurrent quota", len(reservations))
	}
	if err := s.CancelReservation(reservations[0].ID); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		r, err := s.Reserve(user.ID)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		id := string(rune('a' + i))
		if err = s.CompleteReservation(r, id, now, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err = s.FinishSession(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Reserve(user.ID); !errors.Is(err, ErrDailyLimit) {
		t.Fatal("daily quota not enforced", err)
	}
	other, err := Open(s.dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err = other.RecoverUsage(); err != nil {
		t.Fatal(err)
	}
	if _, err = other.Reserve(user.ID); !errors.Is(err, ErrDailyLimit) {
		t.Fatal("restart reset daily usage", err)
	}
	account, err := other.Account(user.ID)
	if err != nil || account.SessionsToday != 3 || account.User.TotalSessions != 3 || account.ActiveSessions != 0 {
		t.Fatal("persistent usage incorrect", account, err)
	}
}
func TestAdminAuthorizationSuspensionAndSuperAdmin(t *testing.T) {
	s, owner := businessStore(t)
	user, password := signupUser(t, s, "user@example.com")
	admin, err := s.CreateUser(owner, "admin@example.com", testPassword(t), AdminRole)
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []User{user, admin} {
		if _, err := s.Update(actor, user.ID, SuperAdminRole, ""); !errors.Is(err, ErrForbidden) {
			t.Fatal("client escalation accepted", err)
		}
	}
	if _, err = s.Update(admin, user.ID, "", Suspended); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Login(user.Email, password); err != nil {
		t.Fatal("suspended user cannot read account", err)
	}
	if _, err = s.Reserve(user.ID); !errors.Is(err, ErrSuspended) {
		t.Fatal("suspended user could launch", err)
	}
	if _, err = s.Update(admin, user.ID, "", Enabled); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(admin, user.ID, "", Disabled); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Reserve(user.ID); !errors.Is(err, ErrSuspended) {
		t.Fatal("disabled user could launch", err)
	}
	for range 12 {
		r, err := s.Reserve(owner.ID)
		if err != nil || !r.Entitlement.Unlimited {
			t.Fatal("super admin has user quota", err)
		}
	}
	if err = s.ChangeAccess(admin, owner.ID, AccessChange{Kind: "FREE", Days: 1}); !errors.Is(err, ErrForbidden) {
		t.Fatal("admin changed super admin access", err)
	}
	if _, err = s.UpdateSettings(user, initialSettings()); !errors.Is(err, ErrForbidden) {
		t.Fatal("user changed settings", err)
	}
	if _, err = s.SavePlan(user, "", Plan{Name: "Hack"}); err == nil {
		t.Fatal("user created plan")
	}
}
func TestPlansIndependentPricesSubscriptionsAndSnapshots(t *testing.T) {
	s, owner := businessStore(t)
	user, _ := signupUser(t, s, "paid@example.com")
	setFreeExpiry(t, s, user.ID, time.Now().Add(-time.Hour))
	p := testPlan(t, s, owner)
	created := p.CreatedAt
	p.NGNPrice = 210099
	p, err := s.SavePlan(owner, p.ID, p)
	if err != nil || p.USDPrice != 350 || p.NGNPrice != 210099 || !p.CreatedAt.Equal(created) {
		t.Fatal("independent NGN edit failed", err)
	}
	p.USDPrice = 499
	p, err = s.SavePlan(owner, p.ID, p)
	if err != nil || p.NGNPrice != 210099 || p.USDPrice != 499 {
		t.Fatal("independent USD edit failed", err)
	}
	sub, err := s.ActivateSubscription(owner, user.ID, Activation{PlanID: p.ID, Currency: "USD", AmountPaid: p.USDPrice, Reference: "manual-receipt"})
	if err != nil || sub.ExpiresAt.Sub(sub.StartedAt) != 7*24*time.Hour {
		t.Fatal("manual activation or duration failed", err)
	}
	a, err := s.Account(user.ID)
	if err != nil || !a.Entitlement.CanStart || a.Entitlement.AccessType != "PAID" || a.Entitlement.DailySessions != 5 || a.Entitlement.ConcurrentSessions != 2 || a.Entitlement.SessionMinutes != 20 {
		t.Fatal("paid limits incorrect", a, err)
	}
	p.Enabled = false
	p.DailySessions = 9
	if _, err = s.SavePlan(owner, p.ID, p); err != nil {
		t.Fatal(err)
	}
	public, err := s.Plans(nil)
	if err != nil || len(public) != 0 {
		t.Fatal("disabled plan displayed", err)
	}
	a, _ = s.Account(user.ID)
	if !a.Entitlement.CanStart || a.Entitlement.DailySessions != 5 {
		t.Fatal("plan edit silently changed purchase")
	}
	if _, err = s.ActivateSubscription(owner, user.ID, Activation{PlanID: p.ID, Currency: "NGN"}); err == nil {
		t.Fatal("disabled plan activated")
	}
	if err = s.SetSubscriptionStatus(owner, user.ID, sub.ID, "CANCELLED"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Reserve(user.ID); !errors.Is(err, ErrAccess) {
		t.Fatal("cancelled subscription granted access", err)
	}
	if err = s.SetSubscriptionStatus(owner, user.ID, sub.ID, "ACTIVE"); err != nil {
		t.Fatal("restore failed", err)
	}
	expired := time.Now().Add(-time.Hour)
	if err = s.ChangeAccess(owner, user.ID, AccessChange{Kind: "SUBSCRIPTION", ExpiresAt: &expired}); err != nil {
		t.Fatal(err)
	}
	a, _ = s.Account(user.ID)
	if a.SubscriptionStatus != "EXPIRED" || a.Entitlement.CanStart {
		t.Fatal("expired subscription authorized access", a)
	}
	if err = s.SetSubscriptionStatus(owner, user.ID, sub.ID, "ACTIVE"); !errors.Is(err, ErrBusinessInput) {
		t.Fatal("expired subscription restored without renewal", err)
	}
	if err = s.ChangeAccess(owner, user.ID, AccessChange{Kind: "SUBSCRIPTION", Days: 2}); err != nil {
		t.Fatal(err)
	}
	a, _ = s.Account(user.ID)
	if !a.Entitlement.CanStart {
		t.Fatal("admin extension failed")
	}
	audit, err := s.AuditLog(owner)
	if err != nil || len(audit) < 6 {
		t.Fatal("audit missing", err)
	}
	encoded, _ := json.Marshal(audit)
	for _, secret := range []string{"password_hash", "auth_version", "global_browser_auth", "WEBSHARE_PASSWORD"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatal("audit leaked secret", secret)
		}
	}
}
func TestRemindersIdempotenceReadOwnershipAndConfiguration(t *testing.T) {
	s, owner := businessStore(t)
	user, _ := signupUser(t, s, "reminder@example.com")
	other, _ := signupUser(t, s, "other@example.com")
	expiry := *user.FreeExpiresAt
	for _, offset := range []time.Duration{-3 * 24 * time.Hour, -24 * time.Hour, 0} {
		now := expiry.Add(offset)
		for range 2 {
			if err := s.ProcessNotifications(now); err != nil {
				t.Fatal(err)
			}
		}
	}
	notes, unread, err := s.Notifications(user.ID)
	if err != nil || len(notes) != 3 || unread != 3 {
		t.Fatal("reminder count or idempotence", notes, unread, err)
	}
	types := map[string]int{}
	for _, n := range notes {
		types[n.Type]++
	}
	if types["FREE_EXPIRING"] != 2 || types["FREE_EXPIRED"] != 1 {
		t.Fatal("reminder types wrong", types)
	}
	if err = s.ReadNotification(other.ID, notes[0].ID); !errors.Is(err, ErrForbidden) {
		t.Fatal("another user read notification", err)
	}
	if err = s.ReadNotification(user.ID, notes[0].ID); err != nil {
		t.Fatal(err)
	}
	_, unread, _ = s.Notifications(user.ID)
	if unread != 2 {
		t.Fatal("mark read count incorrect")
	}
	if err = s.ReadNotification(user.ID, ""); err != nil {
		t.Fatal(err)
	}
	_, unread, _ = s.Notifications(user.ID)
	if unread != 0 {
		t.Fatal("mark all read count incorrect")
	}
	settings, _ := s.Settings()
	settings.ReminderIntervals = []int{7, 3, 1, 0}
	if _, err = s.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateSettings(owner, Settings{FreeAccessDays: -1}); !errors.Is(err, ErrBusinessInput) {
		t.Fatal("invalid settings accepted")
	}
	future := expiry.Add(7 * 24 * time.Hour)
	setFreeExpiry(t, s, user.ID, future)
	if err = s.ProcessNotifications(future.Add(-7 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	notes, _, _ = s.Notifications(user.ID)
	if len(notes) != 4 {
		t.Fatal("configured 7-day reminder absent")
	}
	settings.ReminderEnabled = false
	settings.ExpirationNotifications = false
	if _, err = s.UpdateSettings(owner, settings); err != nil {
		t.Fatal(err)
	}
	if err = s.ProcessNotifications(future); err != nil {
		t.Fatal(err)
	}
	notes, _, _ = s.Notifications(user.ID)
	if len(notes) != 4 {
		t.Fatal("disabled reminders sent")
	}
}
func TestSubscriptionRemindersAndExpiration(t *testing.T) {
	s, owner := businessStore(t)
	user, _ := signupUser(t, s, "subscription-reminders@example.com")
	p := testPlan(t, s, owner)
	sub, err := s.ActivateSubscription(owner, user.ID, Activation{PlanID: p.ID, Currency: "NGN"})
	if err != nil {
		t.Fatal(err)
	}
	for _, days := range []int{3, 1, 0} {
		for range 2 {
			if err := s.ProcessNotifications(sub.ExpiresAt.Add(-time.Duration(days) * 24 * time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	notes, _, err := s.Notifications(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]int{}
	for _, n := range notes {
		types[n.Type]++
	}
	if types["SUBSCRIPTION_ACTIVATED"] != 1 || types["SUBSCRIPTION_EXPIRING"] != 2 || types["SUBSCRIPTION_EXPIRED"] != 1 {
		t.Fatal("subscription reminders incorrect", types)
	}
	var status string
	if s.sql.QueryRow("SELECT status FROM subscriptions WHERE id=?", sub.ID).Scan(&status) != nil || status != "EXPIRED" {
		t.Fatal("expiration processing did not persist status")
	}
}
func TestLegacyMigrationPreservesOwnerAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	password := testPassword(t)
	hash, err := hashPassword(password, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	legacy := database{Users: []record{{User: User{ID: "existing-owner", Email: DefaultOwnerEmail, Role: SuperAdminRole, Status: Enabled, CreatedAt: now, ProtectedOwner: true, TotalSessions: 9}, PasswordHash: hash, AuthVersion: 2}}}
	data, _ := json.Marshal(legacy)
	if err = os.WriteFile(filepath.Join(dir, "accounts.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, u, err := s.Login(DefaultOwnerEmail, password); err != nil || u.ID != "existing-owner" || u.TotalSessions != 9 {
		t.Fatal("migration broke existing owner", err)
	}
	owner := legacy.Users[0].User
	if _, err = s.CreateUser(owner, "post-migration@example.com", testPassword(t), UserRole); err != nil {
		t.Fatal(err)
	}
	other, err := Open(dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	users, err := other.List(owner)
	if err != nil || len(users) != 2 {
		t.Fatal("repeat migration rewrote users", err)
	}
	preserved, _ := os.ReadFile(filepath.Join(dir, "accounts.json"))
	if string(preserved) != string(data) {
		t.Fatal("legacy recovery copy changed")
	}
}

func TestServerLeaseDoesNotBlockOwnerMaintenance(t *testing.T) {
	s, owner := businessStore(t)
	release, err := s.AcquireServerLease()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	other, err := Open(s.dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if lease, err := other.AcquireServerLease(); err == nil {
		lease()
		t.Fatal("second server acquired live database")
	}
	if _, err := other.CreateUser(owner, "maintenance@example.com", testPassword(t), UserRole); err != nil {
		t.Fatal("lease blocked maintenance command", err)
	}
}
