package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sort"
	"time"
)

type Notification struct {
	ID        string     `json:"id"`
	Type      string     `json:"type"`
	Channel   string     `json:"channel"`
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}

var notificationTitles = map[string]string{
	"FREE_EXPIRING": "Free access expiring soon", "FREE_EXPIRED": "Free access expired",
	"SUBSCRIPTION_ACTIVATED": "Subscription activated", "SUBSCRIPTION_EXPIRING": "Subscription expiring soon",
	"SUBSCRIPTION_EXPIRED": "Subscription expired", "SUBSCRIPTION_CANCELLED": "Subscription cancelled",
	"ACCESS_EXTENDED": "Access updated", "ACCOUNT_SUSPENDED": "Account suspended", "ACCOUNT_RESTORED": "Account restored",
}

func notify(db *database, userID, typ, message, key string) error {
	return notifyAt(db, userID, typ, message, key, time.Now().UTC())
}
func notifyAt(db *database, userID, typ, message, key string, now time.Time) error {
	title, ok := notificationTitles[typ]
	if !ok {
		return ErrBusinessInput
	}
	id, err := randomHex(16)
	if err != nil {
		return ErrStorage
	}
	_, err = db.tx.Exec("INSERT INTO notifications(id,user_id,type,channel,title,message,created_at,dedupe_key) VALUES(?,?,?,'IN_APP',?,?,?,?) ON CONFLICT(dedupe_key) DO NOTHING", id, userID, typ, title, message, stamp(now), key)
	if err != nil {
		return ErrStorage
	}
	return nil
}
func notificationsDB(db *database, userID string) ([]Notification, int, error) {
	var unread int
	if db.tx.QueryRow("SELECT count(*) FROM notifications WHERE user_id=? AND read_at IS NULL", userID).Scan(&unread) != nil {
		return nil, 0, ErrStorage
	}
	rows, err := db.tx.Query("SELECT id,type,channel,title,message,created_at,read_at FROM notifications WHERE user_id=? ORDER BY created_at DESC LIMIT 200", userID)
	if err != nil {
		return nil, 0, ErrStorage
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var n Notification
		var created string
		var read sql.NullString
		if rows.Scan(&n.ID, &n.Type, &n.Channel, &n.Title, &n.Message, &created, &read) != nil {
			return nil, 0, ErrStorage
		}
		n.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, 0, ErrStorage
		}
		n.ReadAt, err = readTime(read)
		if err != nil {
			return nil, 0, ErrStorage
		}
		items = append(items, n)
	}
	if rows.Err() != nil {
		return nil, 0, ErrStorage
	}
	return items, unread, nil
}
func (s *Store) Notifications(userID string) ([]Notification, int, error) {
	var items []Notification
	var unread int
	err := s.withDB(false, func(db *database) error {
		if _, err := userDB(db, userID); err != nil {
			return err
		}
		var err error
		items, unread, err = notificationsDB(db, userID)
		return err
	})
	return items, unread, err
}
func (s *Store) ReadNotification(userID, id string) error {
	return s.withDB(true, func(db *database) error {
		if _, err := userDB(db, userID); err != nil {
			return err
		}
		query := "UPDATE notifications SET read_at=COALESCE(read_at,?) WHERE user_id=?"
		args := []any{stamp(time.Now()), userID}
		if id != "" {
			query += " AND id=?"
			args = append(args, id)
		}
		result, err := db.tx.Exec(query, args...)
		if err != nil {
			return ErrStorage
		}
		if id != "" {
			n, err := result.RowsAffected()
			if err != nil {
				return ErrStorage
			}
			if n == 0 {
				return ErrForbidden
			}
		}
		return nil
	})
}
func reminder(db *database, settings Settings, userID, resource, prefix string, expiry, now time.Time) error {
	if !now.Before(expiry) {
		if !settings.ExpirationNotifications {
			return nil
		}
		message := "Your free access has expired. Choose a plan to continue."
		if prefix == "SUBSCRIPTION" {
			message = "Your subscription has expired. Renew manually to continue."
		}
		return notifyAt(db, userID, prefix+"_EXPIRED", message, resource+":"+stamp(expiry)+":expired", now)
	}
	if !settings.ReminderEnabled {
		return nil
	}
	// Deliver the current reminder window only. A restart after the 3-day window
	// creates the 1-day reminder, without backfilling obsolete reminders.
	intervals := append([]int(nil), settings.ReminderIntervals...)
	sort.Ints(intervals)
	remaining := expiry.Sub(now)
	for _, days := range intervals {
		if days <= 0 || remaining > time.Duration(days)*24*time.Hour {
			continue
		}
		message := fmt.Sprintf("Your access expires in %d day(s). View plans to avoid interruption.", int((remaining+24*time.Hour-1)/(24*time.Hour)))
		return notifyAt(db, userID, prefix+"_EXPIRING", message, fmt.Sprintf("%s:%s:%d", resource, stamp(expiry), days), now)
	}
	return nil
}

// ProcessNotifications is transactional and idempotent, including restarts and
// settings changes. EMAIL_READY is a reserved delivery channel; no email is sent.
func (s *Store) ProcessNotifications(now time.Time) error {
	return s.withDB(true, func(db *database) error {
		settings, err := settingsDB(db)
		if err != nil {
			return err
		}
		for _, u := range db.Users {
			if !u.IsAdmin() && u.FreeExpiresAt != nil {
				if err = reminder(db, settings, u.ID, "free:"+u.ID, "FREE", *u.FreeExpiresAt, now); err != nil {
					return err
				}
			}
		}
		rows, err := db.tx.Query("SELECT " + subscriptionColumns + " FROM subscriptions WHERE status IN ('ACTIVE','EXPIRED')")
		if err != nil {
			return ErrStorage
		}
		subs := []Subscription{}
		for rows.Next() {
			sub, err := scanSubscription(rows)
			if err != nil {
				rows.Close()
				return err
			}
			subs = append(subs, sub)
		}
		readErr := rows.Err()
		rows.Close()
		if readErr != nil {
			return ErrStorage
		}
		for _, sub := range subs {
			if err = reminder(db, settings, sub.UserID, "sub:"+sub.ID, "SUBSCRIPTION", sub.ExpiresAt, now); err != nil {
				return err
			}
			if sub.Status == "ACTIVE" && !now.Before(sub.ExpiresAt) {
				if _, err = db.tx.Exec("UPDATE subscriptions SET status='EXPIRED',updated_at=? WHERE id=? AND status='ACTIVE'", stamp(now), sub.ID); err != nil {
					return ErrStorage
				}
			}
		}
		return nil
	})
}
func (s *Store) RunNotifications(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := s.ProcessNotifications(time.Now().UTC()); err != nil && ctx.Err() == nil && s.ctx.Err() == nil {
			slog.Warn("notification storage unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
