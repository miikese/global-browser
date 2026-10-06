package accounts

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrAccess          = errors.New("Your free access has expired. Choose a plan to continue.")
	ErrSuspended       = errors.New("Your account is suspended. Contact an administrator.")
	ErrDailyLimit      = errors.New("Your daily session allowance has been used. Try again tomorrow or choose another plan.")
	ErrConcurrentLimit = errors.New("Your concurrent session allowance has been reached. End a session to continue.")
	ErrBusinessInput   = errors.New("Check the values: use whole non-negative minor-unit prices, positive limits and a valid duration.")
	ErrSignupPassword  = errors.New("Use a password between 12 and 72 UTF-8 bytes, and enter the same password twice.")
)

// Keep a stable error category while showing the actual server-calculated
// reason (no grant, free expiry, cancelled subscription or account suspension).
type AccessDenied struct{ Message string }

func (e AccessDenied) Error() string        { return e.Message }
func (e AccessDenied) Is(target error) bool { return target == ErrAccess }

type Settings struct {
	FreeModeEnabled         bool  `json:"free_mode_enabled"`
	FreeAccessDays          int   `json:"free_access_days"`
	FreeDailySessions       int   `json:"free_daily_sessions"`
	FreeSessionMinutes      int   `json:"free_session_minutes"`
	FreeConcurrentSessions  int   `json:"free_concurrent_sessions"`
	ReminderEnabled         bool  `json:"reminder_enabled"`
	ReminderIntervals       []int `json:"reminder_intervals"`
	ExpirationNotifications bool  `json:"expiration_notifications"`
}

func initialSettings() Settings {
	// No trial length or paid price is chosen on behalf of the operator.
	return Settings{FreeDailySessions: 3, FreeSessionMinutes: 10, FreeConcurrentSessions: 1, ReminderEnabled: true, ReminderIntervals: []int{3, 1, 0}, ExpirationNotifications: true}
}
func settingsDB(db *database) (Settings, error) {
	var value string
	var settings Settings
	if db.tx.QueryRow("SELECT value FROM system_settings WHERE id=1").Scan(&value) != nil || json.Unmarshal([]byte(value), &settings) != nil {
		return settings, ErrStorage
	}
	return settings, nil
}
func (s *Store) Settings() (Settings, error) {
	var result Settings
	err := s.withDB(false, func(db *database) error { var err error; result, err = settingsDB(db); return err })
	return result, err
}
func validLimits(daily, minutes, concurrent int) bool {
	return daily >= 1 && daily <= 100000 && minutes >= 1 && minutes <= 1440 && concurrent >= 1 && concurrent <= 32
}
func (s *Store) UpdateSettings(actor User, input Settings) (Settings, error) {
	if input.FreeAccessDays < 0 || input.FreeAccessDays > 3650 || input.FreeModeEnabled && input.FreeAccessDays < 1 || !validLimits(input.FreeDailySessions, input.FreeSessionMinutes, input.FreeConcurrentSessions) || len(input.ReminderIntervals) > 32 {
		return Settings{}, ErrBusinessInput
	}
	seen := map[int]bool{}
	for _, d := range input.ReminderIntervals {
		if d < 0 || d > 3650 || seen[d] {
			return Settings{}, ErrBusinessInput
		}
		seen[d] = true
	}
	sort.Sort(sort.Reverse(sort.IntSlice(input.ReminderIntervals)))
	err := s.withDB(true, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		old, err := settingsDB(db)
		if err != nil {
			return err
		}
		value, _ := json.Marshal(input)
		if _, err = db.tx.Exec("UPDATE system_settings SET value=?,updated_at=? WHERE id=1", string(value), stamp(time.Now())); err != nil {
			return ErrStorage
		}
		action := "SETTINGS_UPDATED"
		if old.FreeAccessDays != input.FreeAccessDays {
			action = "FREE_DAYS_CHANGED"
		}
		return audit(db, actor.ID, action, "system_settings", old, input)
	})
	return input, err
}
func initializeFree(db *database, u *User, now time.Time) error {
	settings, err := settingsDB(db)
	if err != nil {
		return err
	}
	u.FreeStartedAt = &now
	if settings.FreeModeEnabled {
		expiry := now.Add(time.Duration(settings.FreeAccessDays) * 24 * time.Hour)
		u.FreeExpiresAt = &expiry
	}
	return nil
}
func (s *Store) Signup(email, password, confirmation string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if len(password) < 12 || len(password) > 72 || password != confirmation || !utf8.ValidString(password) {
		return User{}, ErrSignupPassword
	}
	hash, err := hashPassword(password, s.cost)
	if err != nil {
		return User{}, err
	}
	var result User
	err = s.withDB(true, func(db *database) error {
		for _, u := range db.Users {
			if u.Email == email {
				return ErrExists
			}
		}
		if len(db.Users) >= 10000 {
			return ErrStorage
		}
		id, err := randomHex(16)
		if err != nil {
			return ErrStorage
		}
		now := time.Now().UTC()
		u := record{User: User{ID: id, Email: email, Role: UserRole, Status: Enabled, CreatedAt: now, UpdatedAt: now}, PasswordHash: hash, AuthVersion: 1}
		if err = initializeFree(db, &u.User, now); err != nil {
			return err
		}
		db.Users = append(db.Users, u)
		result = u.User
		return nil
	})
	return result, err
}

type Plan struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Description        string    `json:"description"`
	DurationDays       int       `json:"duration_days"`
	BillingPeriod      string    `json:"billing_period"`
	Enabled            bool      `json:"enabled"`
	NGNPrice           int64     `json:"ngn_price"`
	USDPrice           int64     `json:"usd_price"`
	DailySessions      int       `json:"daily_sessions"`
	SessionMinutes     int       `json:"session_minutes"`
	ConcurrentSessions int       `json:"concurrent_sessions"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (p Plan) price(currency string) (int64, error) {
	if currency == "NGN" {
		return p.NGNPrice, nil
	}
	if currency == "USD" {
		return p.USDPrice, nil
	}
	return 0, ErrBusinessInput
}

type scanner interface{ Scan(...any) error }

const planColumns = "id,name,description,duration_days,billing_period,enabled,ngn_price,usd_price,daily_sessions,session_minutes,concurrent_sessions,created_at,updated_at"

func scanPlan(row scanner) (Plan, error) {
	var p Plan
	var created, updated string
	if err := row.Scan(&p.ID, &p.Name, &p.Description, &p.DurationDays, &p.BillingPeriod, &p.Enabled, &p.NGNPrice, &p.USDPrice, &p.DailySessions, &p.SessionMinutes, &p.ConcurrentSessions, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return p, ErrForbidden
		}
		return p, ErrStorage
	}
	var err error
	p.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return p, ErrStorage
	}
	p.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		return p, ErrStorage
	}
	return p, nil
}
func plansDB(db *database, public bool) ([]Plan, error) {
	query := "SELECT " + planColumns + " FROM plans"
	if public {
		query += " WHERE enabled=1"
	}
	query += " ORDER BY duration_days,name"
	rows, err := db.tx.Query(query)
	if err != nil {
		return nil, ErrStorage
	}
	defer rows.Close()
	plans := []Plan{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	if rows.Err() != nil {
		return nil, ErrStorage
	}
	return plans, nil
}
func (s *Store) Plans(actor *User) ([]Plan, error) {
	var plans []Plan
	err := s.withDB(false, func(db *database) error {
		if actor != nil {
			if _, err := adminActor(db, *actor); err != nil {
				return err
			}
		}
		var err error
		plans, err = plansDB(db, actor == nil)
		return err
	})
	return plans, err
}
func (s *Store) SavePlan(actor User, id string, p Plan) (Plan, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	if len(p.Name) < 1 || len(p.Name) > 80 || len(p.Description) > 1200 || p.DurationDays < 1 || p.DurationDays > 3650 || (p.BillingPeriod != "WEEKLY" && p.BillingPeriod != "MONTHLY" && p.BillingPeriod != "CUSTOM") || p.NGNPrice < 0 || p.USDPrice < 0 || p.NGNPrice > 1000000000000 || p.USDPrice > 1000000000000 || !validLimits(p.DailySessions, p.SessionMinutes, p.ConcurrentSessions) {
		return Plan{}, ErrBusinessInput
	}
	err := s.withDB(true, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		now := time.Now().UTC()
		var old any
		action := "PLAN_CREATED"
		if id == "" {
			var err error
			id, err = randomHex(16)
			if err != nil {
				return ErrStorage
			}
			p.CreatedAt = now
		} else {
			previous, err := scanPlan(db.tx.QueryRow("SELECT "+planColumns+" FROM plans WHERE id=?", id))
			if err != nil {
				return err
			}
			old = previous
			p.CreatedAt = previous.CreatedAt
			action = "PLAN_UPDATED"
			if previous.NGNPrice != p.NGNPrice || previous.USDPrice != p.USDPrice {
				action = "PLAN_PRICE_CHANGED"
			}
			if previous.Enabled && !p.Enabled {
				action = "PLAN_DISABLED"
			}
		}
		p.ID = id
		p.UpdatedAt = now
		_, err := db.tx.Exec(`INSERT INTO plans(`+planColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,description=excluded.description,duration_days=excluded.duration_days,billing_period=excluded.billing_period,enabled=excluded.enabled,ngn_price=excluded.ngn_price,usd_price=excluded.usd_price,daily_sessions=excluded.daily_sessions,session_minutes=excluded.session_minutes,concurrent_sessions=excluded.concurrent_sessions,updated_at=excluded.updated_at`, p.ID, p.Name, p.Description, p.DurationDays, p.BillingPeriod, p.Enabled, p.NGNPrice, p.USDPrice, p.DailySessions, p.SessionMinutes, p.ConcurrentSessions, stamp(p.CreatedAt), stamp(p.UpdatedAt))
		if err != nil {
			return ErrStorage
		}
		return audit(db, actor.ID, action, p.ID, old, p)
	})
	return p, err
}

type Subscription struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	PlanID     string    `json:"plan_id"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Currency   string    `json:"currency"`
	AmountPaid int64     `json:"amount_paid"`
	PaymentID  string    `json:"payment_id,omitempty"`
	Reference  string    `json:"reference"`
	Plan       Plan      `json:"plan"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

const subscriptionColumns = "id,user_id,plan_id,status,started_at,expires_at,currency,amount_paid,payment_id,reference,plan_snapshot,created_at,updated_at"

func scanSubscription(row scanner) (Subscription, error) {
	var sub Subscription
	var start, expiry, created, updated, snapshot string
	var payment sql.NullString
	if err := row.Scan(&sub.ID, &sub.UserID, &sub.PlanID, &sub.Status, &start, &expiry, &sub.Currency, &sub.AmountPaid, &payment, &sub.Reference, &snapshot, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sub, ErrForbidden
		}
		return sub, ErrStorage
	}
	sub.PaymentID = payment.String
	for _, v := range []struct {
		value  string
		target *time.Time
	}{{start, &sub.StartedAt}, {expiry, &sub.ExpiresAt}, {created, &sub.CreatedAt}, {updated, &sub.UpdatedAt}} {
		t, err := time.Parse(time.RFC3339Nano, v.value)
		if err != nil {
			return sub, ErrStorage
		}
		*v.target = t
	}
	if json.Unmarshal([]byte(snapshot), &sub.Plan) != nil {
		return sub, ErrStorage
	}
	return sub, nil
}
func subscriptionsDB(db *database, id string) ([]Subscription, error) {
	rows, err := db.tx.Query("SELECT "+subscriptionColumns+" FROM subscriptions WHERE user_id=? ORDER BY created_at DESC", id)
	if err != nil {
		return nil, ErrStorage
	}
	defer rows.Close()
	subs := []Subscription{}
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		if sub.Status == "ACTIVE" && !time.Now().Before(sub.ExpiresAt) {
			sub.Status = "EXPIRED"
		}
		subs = append(subs, sub)
	}
	if rows.Err() != nil {
		return nil, ErrStorage
	}
	return subs, nil
}
func targetUser(db *database, actor User, id string) (*record, error) {
	current, err := adminActor(db, actor)
	if err != nil {
		return nil, err
	}
	for i := range db.Users {
		u := &db.Users[i]
		if u.ID == id {
			if u.ProtectedOwner || u.Role == SuperAdminRole || u.ID == current.ID || current.Role == AdminRole && u.Role != UserRole {
				return nil, ErrForbidden
			}
			return u, nil
		}
	}
	return nil, ErrForbidden
}
func userDB(db *database, id string) (User, error) {
	for _, u := range db.Users {
		if u.ID == id {
			return u.User, nil
		}
	}
	return User{}, ErrForbidden
}

type Entitlement struct {
	State              string     `json:"state"`
	AccessType         string     `json:"access_type"`
	CanStart           bool       `json:"can_start"`
	Reason             string     `json:"reason"`
	ExpiresAt          *time.Time `json:"expires_at,omitempty"`
	DaysRemaining      int        `json:"days_remaining"`
	DailySessions      int        `json:"daily_sessions"`
	SessionMinutes     int        `json:"session_minutes"`
	ConcurrentSessions int        `json:"concurrent_sessions"`
	Unlimited          bool       `json:"unlimited"`
	Plan               *Plan      `json:"plan,omitempty"`
}

func entitlementDB(db *database, id string, now time.Time) (Entitlement, error) {
	u, err := userDB(db, id)
	if err != nil {
		return Entitlement{}, err
	}
	settings, err := settingsDB(db)
	if err != nil {
		return Entitlement{}, err
	}
	e := Entitlement{State: "FREE", AccessType: "NONE", Reason: "Choose a plan to start browsing.", DailySessions: settings.FreeDailySessions, SessionMinutes: settings.FreeSessionMinutes, ConcurrentSessions: settings.FreeConcurrentSessions}
	if u.IsAdmin() {
		e = Entitlement{State: "PAID_ACTIVE", AccessType: u.Role, CanStart: true, Unlimited: u.Role == SuperAdminRole}
	} else {
		subs, err := subscriptionsDB(db, id)
		if err != nil {
			return e, err
		}
		for _, sub := range subs {
			if sub.Status == "ACTIVE" && now.Before(sub.ExpiresAt) {
				expiry := sub.ExpiresAt
				plan := sub.Plan
				e = Entitlement{State: "PAID_ACTIVE", AccessType: "PAID", CanStart: true, ExpiresAt: &expiry, DailySessions: plan.DailySessions, SessionMinutes: plan.SessionMinutes, ConcurrentSessions: plan.ConcurrentSessions, Plan: &plan}
				break
			}
		}
		if !e.CanStart && u.FreeExpiresAt != nil {
			e = Entitlement{State: "EXPIRED", AccessType: "FREE", ExpiresAt: u.FreeExpiresAt, DailySessions: settings.FreeDailySessions, SessionMinutes: settings.FreeSessionMinutes, ConcurrentSessions: settings.FreeConcurrentSessions, Reason: ErrAccess.Error()}
			if u.Complimentary {
				e.AccessType = "COMPLIMENTARY"
			}
			if now.Before(*u.FreeExpiresAt) && (settings.FreeModeEnabled || u.Complimentary) {
				e.CanStart = true
				e.State = "TRIAL_ACTIVE"
				e.Reason = ""
			}
		}
		if !e.CanStart && len(subs) > 0 && (e.ExpiresAt == nil || !subs[0].ExpiresAt.Before(*e.ExpiresAt)) {
			e.State = "EXPIRED"
			e.Reason = "Your subscription is inactive or expired. Choose a plan to continue."
			expiry := subs[0].ExpiresAt
			e.ExpiresAt = &expiry
		}
	}
	if e.ExpiresAt != nil && now.Before(*e.ExpiresAt) {
		remaining := e.ExpiresAt.Sub(now)
		e.DaysRemaining = int((remaining + 24*time.Hour - 1) / (24 * time.Hour))
		threshold := 0
		for _, d := range settings.ReminderIntervals {
			threshold = max(threshold, d)
		}
		if e.CanStart && threshold > 0 && remaining <= time.Duration(threshold)*24*time.Hour {
			e.State = "EXPIRING_SOON"
		}
	}
	if u.Status == Suspended {
		e.CanStart = false
		e.State = "SUSPENDED"
		e.Reason = ErrSuspended.Error()
	}
	if u.Status == Disabled {
		e.CanStart = false
		e.State = "SUSPENDED"
		e.Reason = "Your account is disabled. Contact an administrator."
	}
	return e, nil
}

type Account struct {
	User               User           `json:"user"`
	Entitlement        Entitlement    `json:"entitlement"`
	FreeStatus         string         `json:"free_status"`
	SubscriptionStatus string         `json:"subscription_status"`
	Subscriptions      []Subscription `json:"subscriptions"`
	SessionsToday      int            `json:"sessions_today"`
	ActiveSessions     int            `json:"active_sessions"`
	UnreadCount        int            `json:"unread_count"`
	Notifications      []Notification `json:"notifications"`
}

func usageCounts(db *database, id string, now time.Time) (int, int, error) {
	today := now.UTC().Truncate(24 * time.Hour)
	var daily, active int
	if db.tx.QueryRow("SELECT count(*) FROM usage_records WHERE user_id=? AND created_at>=? AND created_at<?", id, stamp(today), stamp(today.Add(24*time.Hour))).Scan(&daily) != nil {
		return 0, 0, ErrStorage
	}
	if db.tx.QueryRow("SELECT count(*) FROM usage_records WHERE user_id=? AND status IN ('PENDING','ACTIVE') AND (expires_at IS NULL OR expires_at>?)", id, stamp(now)).Scan(&active) != nil {
		return 0, 0, ErrStorage
	}
	return daily, active, nil
}
func accountDB(db *database, id string) (Account, error) {
	var a Account
	var err error
	now := time.Now().UTC()
	if a.User, err = userDB(db, id); err != nil {
		return a, err
	}
	if a.Entitlement, err = entitlementDB(db, id, now); err != nil {
		return a, err
	}
	a.FreeStatus = "NOT_GRANTED"
	if a.User.FreeExpiresAt != nil {
		a.FreeStatus = "EXPIRED"
		if now.Before(*a.User.FreeExpiresAt) {
			a.FreeStatus = "ACTIVE"
			settings, err := settingsDB(db)
			if err != nil {
				return a, err
			}
			if !settings.FreeModeEnabled && !a.User.Complimentary {
				a.FreeStatus = "DISABLED"
			}
		}
	}
	if a.Subscriptions, err = subscriptionsDB(db, id); err != nil {
		return a, err
	}
	a.SubscriptionStatus = "NONE"
	if len(a.Subscriptions) > 0 {
		a.SubscriptionStatus = a.Subscriptions[0].Status
	}
	for _, sub := range a.Subscriptions {
		if sub.Status == "ACTIVE" {
			a.SubscriptionStatus = "ACTIVE"
			break
		}
	}
	if a.SessionsToday, a.ActiveSessions, err = usageCounts(db, id, now); err != nil {
		return a, err
	}
	if a.Notifications, a.UnreadCount, err = notificationsDB(db, id); err != nil {
		return a, err
	}
	return a, nil
}
func (s *Store) Account(id string) (Account, error) {
	var a Account
	err := s.withDB(false, func(db *database) error { var err error; a, err = accountDB(db, id); return err })
	return a, err
}
func (s *Store) AdminAccount(actor User, id string) (Account, error) {
	var a Account
	err := s.withDB(false, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		var err error
		a, err = accountDB(db, id)
		return err
	})
	return a, err
}

type AccessChange struct {
	Kind          string     `json:"kind"`
	Days          int        `json:"days"`
	ExpiresAt     *time.Time `json:"expires_at"`
	Complimentary bool       `json:"complimentary"`
}

func (s *Store) ChangeAccess(actor User, id string, input AccessChange) error {
	if (input.Kind != "FREE" && input.Kind != "SUBSCRIPTION") || (input.Days < 1 || input.Days > 3650) && input.ExpiresAt == nil || input.Days != 0 && input.ExpiresAt != nil || input.ExpiresAt != nil && (input.ExpiresAt.IsZero() || input.ExpiresAt.After(time.Now().Add(3650*24*time.Hour))) || input.Complimentary && input.Kind != "FREE" {
		return ErrBusinessInput
	}
	return s.withDB(true, func(db *database) error {
		u, err := targetUser(db, actor, id)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		expiry := input.ExpiresAt
		var old any
		if input.Kind == "FREE" {
			old = u.User
			if expiry == nil {
				base := now
				if u.FreeExpiresAt != nil && u.FreeExpiresAt.After(base) {
					base = *u.FreeExpiresAt
				}
				t := base.Add(time.Duration(input.Days) * 24 * time.Hour)
				expiry = &t
			}
			u.FreeExpiresAt = expiry
			if u.FreeStartedAt == nil {
				u.FreeStartedAt = &now
			}
			u.Complimentary = input.Complimentary || u.Complimentary
			u.UpdatedAt = now
		} else {
			sub, err := scanSubscription(db.tx.QueryRow("SELECT "+subscriptionColumns+" FROM subscriptions WHERE user_id=? AND status IN ('ACTIVE','EXPIRED') ORDER BY created_at DESC LIMIT 1", id))
			if err != nil {
				return err
			}
			old = sub
			if expiry == nil {
				base := maxTime(now, sub.ExpiresAt)
				t := base.Add(time.Duration(input.Days) * 24 * time.Hour)
				expiry = &t
			}
			status := "ACTIVE"
			if !now.Before(*expiry) {
				status = "EXPIRED"
			}
			if _, err = db.tx.Exec("UPDATE subscriptions SET expires_at=?,status=?,updated_at=? WHERE id=?", stamp(*expiry), status, stamp(now), sub.ID); err != nil {
				return ErrStorage
			}
		}
		if err = audit(db, actor.ID, "USER_ACCESS_EXTENDED", id, old, input); err != nil {
			return err
		}
		return notify(db, id, "ACCESS_EXTENDED", "Your access expiry was updated to "+expiry.UTC().Format("2 Jan 2006 15:04 UTC")+".", "access:"+id+":"+stamp(now))
	})
}
func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

type Activation struct {
	PlanID     string `json:"plan_id"`
	Currency   string `json:"currency"`
	AmountPaid int64  `json:"amount_paid"`
	Reference  string `json:"reference"`
}

func activateDB(db *database, id string, p Plan, currency string, amount int64, reference, paymentID string, now time.Time) (Subscription, error) {
	subID, err := randomHex(16)
	if err != nil {
		return Subscription{}, ErrStorage
	}
	sub := Subscription{ID: subID, UserID: id, PlanID: p.ID, Status: "ACTIVE", StartedAt: now, ExpiresAt: now.Add(time.Duration(p.DurationDays) * 24 * time.Hour), Currency: currency, AmountPaid: amount, Reference: reference, PaymentID: paymentID, Plan: p, CreatedAt: now, UpdatedAt: now}
	if _, err = db.tx.Exec("UPDATE subscriptions SET status='CANCELLED',updated_at=? WHERE user_id=? AND status='ACTIVE'", stamp(now), id); err != nil {
		return sub, ErrStorage
	}
	snapshot, _ := json.Marshal(p)
	var payment any
	if paymentID != "" {
		payment = paymentID
	}
	if _, err = db.tx.Exec("INSERT INTO subscriptions("+subscriptionColumns+") VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", sub.ID, id, p.ID, sub.Status, stamp(now), stamp(sub.ExpiresAt), currency, amount, payment, reference, string(snapshot), stamp(now), stamp(now)); err != nil {
		return sub, ErrStorage
	}
	return sub, notify(db, id, "SUBSCRIPTION_ACTIVATED", "Your "+p.Name+" plan is active until "+sub.ExpiresAt.Format("2 Jan 2006 15:04 UTC")+".", "subscription:"+sub.ID+":activated")
}
func (s *Store) ActivateSubscription(actor User, id string, input Activation) (Subscription, error) {
	if (input.Currency != "NGN" && input.Currency != "USD") || input.AmountPaid < 0 || input.AmountPaid > 1000000000000 || len(input.Reference) > 200 {
		return Subscription{}, ErrBusinessInput
	}
	var sub Subscription
	err := s.withDB(true, func(db *database) error {
		if _, err := targetUser(db, actor, id); err != nil {
			return err
		}
		p, err := scanPlan(db.tx.QueryRow("SELECT "+planColumns+" FROM plans WHERE id=? AND enabled=1", input.PlanID))
		if err != nil {
			return err
		}
		sub, err = activateDB(db, id, p, input.Currency, input.AmountPaid, input.Reference, "", time.Now().UTC())
		if err != nil {
			return err
		}
		return audit(db, actor.ID, "SUBSCRIPTION_ACTIVATED", sub.ID, nil, sub)
	})
	return sub, err
}
func (s *Store) SetSubscriptionStatus(actor User, id, subID, status string) error {
	if status != "ACTIVE" && status != "CANCELLED" && status != "SUSPENDED" {
		return ErrBusinessInput
	}
	return s.withDB(true, func(db *database) error {
		if _, err := targetUser(db, actor, id); err != nil {
			return err
		}
		sub, err := scanSubscription(db.tx.QueryRow("SELECT "+subscriptionColumns+" FROM subscriptions WHERE id=? AND user_id=?", subID, id))
		if err != nil {
			return err
		}
		if status == "ACTIVE" && !time.Now().Before(sub.ExpiresAt) {
			return ErrBusinessInput
		}
		if status == sub.Status {
			return nil
		}
		if status == "ACTIVE" {
			var n int
			if db.tx.QueryRow("SELECT count(*) FROM subscriptions WHERE user_id=? AND status='ACTIVE' AND id<>?", id, subID).Scan(&n) != nil {
				return ErrStorage
			}
			if n > 0 {
				return ErrBusinessInput
			}
		}
		now := time.Now().UTC()
		if _, err = db.tx.Exec("UPDATE subscriptions SET status=?,updated_at=? WHERE id=?", status, stamp(now), subID); err != nil {
			return ErrStorage
		}
		typ := "SUBSCRIPTION_CANCELLED"
		message := "Your subscription was cancelled."
		if status == "ACTIVE" {
			typ = "SUBSCRIPTION_ACTIVATED"
			message = "Your subscription was restored."
		}
		if status == "SUSPENDED" {
			message = "Your subscription was suspended."
		}
		if err = audit(db, actor.ID, "SUBSCRIPTION_"+status, subID, sub.Status, status); err != nil {
			return err
		}
		return notify(db, id, typ, message, "sub-status:"+subID+":"+stamp(now))
	})
}

type AuditEntry struct {
	ID          string          `json:"id"`
	AdminUserID string          `json:"admin_user_id"`
	Action      string          `json:"action"`
	Target      string          `json:"target"`
	OldValue    json.RawMessage `json:"old_value"`
	NewValue    json.RawMessage `json:"new_value"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Callers pass only public models and settings, never authentication records.
func audit(db *database, actor, action, target string, old, new any) error {
	id, err := randomHex(16)
	if err != nil {
		return ErrStorage
	}
	oldJSON, err := json.Marshal(old)
	if err != nil {
		return ErrStorage
	}
	newJSON, err := json.Marshal(new)
	if err != nil {
		return ErrStorage
	}
	if _, err = db.tx.Exec("INSERT INTO admin_audit_logs(id,admin_user_id,action,target,old_value,new_value,created_at) VALUES(?,?,?,?,?,?,?)", id, actor, action, target, string(oldJSON), string(newJSON), stamp(time.Now())); err != nil {
		return ErrStorage
	}
	return nil
}
func (s *Store) AuditLog(actor User) ([]AuditEntry, error) {
	entries := []AuditEntry{}
	err := s.withDB(false, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		rows, err := db.tx.Query("SELECT id,admin_user_id,action,target,old_value,new_value,created_at FROM admin_audit_logs ORDER BY created_at DESC LIMIT 200")
		if err != nil {
			return ErrStorage
		}
		defer rows.Close()
		for rows.Next() {
			var e AuditEntry
			var old, new, created string
			if rows.Scan(&e.ID, &e.AdminUserID, &e.Action, &e.Target, &old, &new, &created) != nil {
				return ErrStorage
			}
			e.OldValue = json.RawMessage(old)
			e.NewValue = json.RawMessage(new)
			e.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
			if err != nil {
				return ErrStorage
			}
			entries = append(entries, e)
		}
		if rows.Err() != nil {
			return ErrStorage
		}
		return nil
	})
	return entries, err
}
func (s *Store) Overview(actor User) (map[string]int, error) {
	counts := map[string]int{"total_users": 0, "active_users": 0, "free_users": 0, "paid_users": 0, "expired_users": 0, "suspended_users": 0, "sessions_today": 0, "sessions_this_month": 0, "active_browser_sessions": 0}
	err := s.withDB(false, func(db *database) error {
		if _, err := adminActor(db, actor); err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, u := range db.Users {
			counts["total_users"]++
			e, err := entitlementDB(db, u.ID, now)
			if err != nil {
				return err
			}
			if e.CanStart {
				counts["active_users"]++
			}
			if e.CanStart && (e.AccessType == "FREE" || e.AccessType == "COMPLIMENTARY") {
				counts["free_users"]++
			}
			if e.CanStart && e.AccessType == "PAID" {
				counts["paid_users"]++
			}
			if e.State == "EXPIRED" {
				counts["expired_users"]++
			}
			if u.Status != Enabled {
				counts["suspended_users"]++
			}
		}
		today := now.Truncate(24 * time.Hour)
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		for _, v := range []struct {
			key, query string
			args       []any
		}{{"sessions_today", "SELECT count(*) FROM usage_records WHERE status<>'PENDING' AND created_at>=?", []any{stamp(today)}}, {"sessions_this_month", "SELECT count(*) FROM usage_records WHERE status<>'PENDING' AND created_at>=?", []any{stamp(month)}}, {"active_browser_sessions", "SELECT count(*) FROM usage_records WHERE status='ACTIVE' AND (expires_at IS NULL OR expires_at>?)", []any{stamp(now)}}} {
			var n int
			if db.tx.QueryRow(v.query, v.args...).Scan(&n) != nil {
				return ErrStorage
			}
			counts[v.key] = n
		}
		return nil
	})
	return counts, err
}
