package accounts

import (
	"database/sql"
	"errors"
	"time"
)

var ErrAILimit = errors.New("your daily AI allowance has been used; try again tomorrow")

// aiDay is the UTC calendar day; AI quotas reset with daily usage at midnight UTC.
func aiDay(t time.Time) string { return t.UTC().Format("2006-01-02") }

// ReserveAI increments today's AI request count when under the daily limit.
// It runs in one serialized transaction so concurrent requests cannot exceed
// the allowance together.
func (s *Store) ReserveAI(userID string, dailyLimit int) error {
	if dailyLimit < 1 {
		return ErrAILimit
	}
	return s.withDB(true, func(db *database) error {
		var exists int
		if err := db.tx.QueryRow("SELECT COUNT(*) FROM users WHERE id=?", userID).Scan(&exists); err != nil || exists != 1 {
			return ErrForbidden
		}
		day := aiDay(time.Now())
		var used int
		err := db.tx.QueryRow("SELECT requests FROM ai_usage WHERE user_id=? AND day=?", userID, day).Scan(&used)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return ErrStorage
		}
		if used >= dailyLimit {
			return ErrAILimit
		}
		if _, err = db.tx.Exec(`INSERT INTO ai_usage(user_id,day,requests) VALUES(?,?,1)
 ON CONFLICT(user_id,day) DO UPDATE SET requests=requests+1`, userID, day); err != nil {
			return ErrStorage
		}
		return nil
	})
}

// AIUsage returns today's consumed AI requests for the account. A missing row
// means zero requests today.
func (s *Store) AIUsage(userID string) (int, error) {
	var used int
	err := s.withDB(false, func(db *database) error {
		return db.tx.QueryRow("SELECT requests FROM ai_usage WHERE user_id=? AND day=?", userID, aiDay(time.Now())).Scan(&used)
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, ErrStorage
	}
	return used, nil
}
