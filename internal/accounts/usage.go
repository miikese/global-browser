package accounts

import "time"

type Reservation struct {
	ID          string
	UserID      string
	Entitlement Entitlement
}

// Reserve accounts for both pending launches and running sessions under the
// same database lock. A failed launch releases its reservation, not its account.
func (s *Store) Reserve(userID string) (Reservation, error) {
	var r Reservation
	err := s.withDB(true, func(db *database) error {
		now := time.Now().UTC()
		if _, err := db.tx.Exec("DELETE FROM usage_records WHERE status='PENDING' AND expires_at<=?", stamp(now)); err != nil {
			return ErrStorage
		}
		e, err := entitlementDB(db, userID, now)
		if err != nil {
			return err
		}
		if !e.CanStart {
			if e.State == "SUSPENDED" {
				return ErrSuspended
			}
			return AccessDenied{Message: e.Reason}
		}
		daily, active, err := usageCounts(db, userID, now)
		if err != nil {
			return err
		}
		if e.DailySessions > 0 && daily >= e.DailySessions {
			return ErrDailyLimit
		}
		if e.ConcurrentSessions > 0 && active >= e.ConcurrentSessions {
			return ErrConcurrentLimit
		}
		id, err := randomHex(16)
		if err != nil {
			return ErrStorage
		}
		if _, err = db.tx.Exec("INSERT INTO usage_records(id,user_id,status,created_at,expires_at) VALUES(?,?,'PENDING',?,?)", id, userID, stamp(now), stamp(now.Add(5*time.Minute))); err != nil {
			return ErrStorage
		}
		r = Reservation{ID: id, UserID: userID, Entitlement: e}
		return nil
	})
	return r, err
}
func (s *Store) CancelReservation(id string) error {
	return s.withDB(true, func(db *database) error {
		if _, err := db.tx.Exec("DELETE FROM usage_records WHERE id=? AND status='PENDING'", id); err != nil {
			return ErrStorage
		}
		return nil
	})
}
func (s *Store) CompleteReservation(r Reservation, sessionID string, created, expires time.Time) error {
	return s.withDB(true, func(db *database) error {
		now := time.Now().UTC()
		e, err := entitlementDB(db, r.UserID, now)
		if err != nil {
			return err
		}
		if !e.CanStart {
			return AccessDenied{Message: e.Reason}
		}
		daily, active, err := usageCounts(db, r.UserID, now)
		if err != nil {
			return err
		}
		if e.DailySessions > 0 && daily > e.DailySessions {
			return ErrDailyLimit
		}
		if e.ConcurrentSessions > 0 && active > e.ConcurrentSessions {
			return ErrConcurrentLimit
		}
		if !e.Unlimited && (expires.IsZero() || e.ExpiresAt != nil && expires.After(*e.ExpiresAt) || e.SessionMinutes > 0 && expires.Sub(created) > time.Duration(e.SessionMinutes)*time.Minute) {
			return ErrAccess
		}
		var expiry any
		if !expires.IsZero() {
			expiry = stamp(expires)
		}
		result, err := db.tx.Exec("UPDATE usage_records SET session_id=?,status='ACTIVE',expires_at=? WHERE id=? AND user_id=? AND status='PENDING' AND expires_at>?", sessionID, expiry, r.ID, r.UserID, stamp(now))
		if err != nil {
			return ErrStorage
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return ErrStorage
		}
		for i := range db.Users {
			if db.Users[i].ID == r.UserID {
				db.Users[i].TotalSessions++
				return nil
			}
		}
		return ErrForbidden
	})
}
func (s *Store) FinishSession(sessionID string) error {
	return s.withDB(true, func(db *database) error {
		if _, err := db.tx.Exec("UPDATE usage_records SET status='ENDED',ended_at=? WHERE session_id=? AND status='ACTIVE'", stamp(time.Now()), sessionID); err != nil {
			return ErrStorage
		}
		return nil
	})
}

// Only the server calls this at startup. Owner CLI reads never reset live usage.
// Daily totals survive restart; interrupted launches do not consume allowance.
func (s *Store) RecoverUsage() error {
	return s.withDB(true, func(db *database) error {
		if _, err := db.tx.Exec("DELETE FROM usage_records WHERE status='PENDING'"); err != nil {
			return ErrStorage
		}
		if _, err := db.tx.Exec("UPDATE usage_records SET status='ENDED',ended_at=? WHERE status='ACTIVE'", stamp(time.Now())); err != nil {
			return ErrStorage
		}
		return nil
	})
}
