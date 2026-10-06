package accounts

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Payment contains only provider references and integer minor units. No card
// data, provider secrets, hosted-flow tokens or webhook bodies are persisted.
type Payment struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	PlanID            string     `json:"plan_id"`
	Provider          string     `json:"provider"`
	ProviderReference string     `json:"provider_reference"`
	Amount            int64      `json:"amount"`
	Currency          string     `json:"currency"`
	Status            string     `json:"status"`
	Plan              Plan       `json:"-"`
	CreatedAt         time.Time  `json:"created_at"`
	VerifiedAt        *time.Time `json:"verified_at,omitempty"`
}

const paymentColumns = "id,user_id,plan_id,provider,provider_reference,amount,currency,status,plan_snapshot,created_at,verified_at"

func scanPayment(row scanner) (Payment, error) {
	var p Payment
	var snapshot, created string
	var verified sql.NullString
	if row.Scan(&p.ID, &p.UserID, &p.PlanID, &p.Provider, &p.ProviderReference, &p.Amount, &p.Currency, &p.Status, &snapshot, &created, &verified) != nil {
		return p, ErrForbidden
	}
	var err error
	if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return p, ErrStorage
	}
	if p.VerifiedAt, err = readTime(verified); err != nil {
		return p, ErrStorage
	}
	if json.Unmarshal([]byte(snapshot), &p.Plan) != nil {
		return p, ErrStorage
	}
	return p, nil
}
func (s *Store) CreatePayment(userID, planID, provider, currency string) (Payment, error) {
	var payment Payment
	if len(provider) < 1 || len(provider) > 50 {
		return payment, ErrBusinessInput
	}
	err := s.withDB(true, func(db *database) error {
		u, err := userDB(db, userID)
		if err != nil || u.Status != Enabled {
			return ErrForbidden
		}
		plan, err := scanPlan(db.tx.QueryRow("SELECT "+planColumns+" FROM plans WHERE id=? AND enabled=1", planID))
		if err != nil {
			return err
		}
		amount, err := plan.price(currency)
		if err != nil {
			return err
		}
		id, err := randomHex(16)
		if err != nil {
			return ErrStorage
		}
		now := time.Now().UTC()
		payment = Payment{ID: id, UserID: userID, PlanID: plan.ID, Provider: provider, ProviderReference: id, Amount: amount, Currency: currency, Status: "PENDING", Plan: plan, CreatedAt: now}
		snapshot, _ := json.Marshal(plan)
		if _, err = db.tx.Exec("INSERT INTO payments("+paymentColumns+") VALUES(?,?,?,?,?,?,?,?,?,?,NULL)", id, userID, plan.ID, provider, id, amount, currency, payment.Status, string(snapshot), stamp(now)); err != nil {
			return ErrStorage
		}
		return nil
	})
	return payment, err
}
func (s *Store) SetPaymentReference(id, reference string) error {
	if len(reference) < 1 || len(reference) > 200 {
		return ErrBusinessInput
	}
	return s.withDB(true, func(db *database) error {
		result, err := db.tx.Exec("UPDATE payments SET provider_reference=? WHERE id=? AND status='PENDING'", reference, id)
		if err != nil {
			return ErrStorage
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return ErrForbidden
		}
		return nil
	})
}
func (s *Store) Payment(id string) (Payment, error) {
	var p Payment
	err := s.withDB(false, func(db *database) error {
		var err error
		p, err = scanPayment(db.tx.QueryRow("SELECT "+paymentColumns+" FROM payments WHERE id=?", id))
		return err
	})
	return p, err
}

// This is a server-internal settlement primitive, with no HTTP route. The
// provider service calls it only after verification or signature validation.
func (s *Store) SettlePayment(id, provider, reference, event string, amount int64, currency string) (Subscription, error) {
	var sub Subscription
	if len(event) < 1 || len(event) > 200 {
		return sub, ErrBusinessInput
	}
	err := s.withDB(true, func(db *database) error {
		p, err := scanPayment(db.tx.QueryRow("SELECT "+paymentColumns+" FROM payments WHERE id=?", id))
		if err != nil {
			return err
		}
		if p.Provider != provider || p.ProviderReference != reference || p.Amount != amount || p.Currency != currency {
			return ErrForbidden
		}
		if p.Status == "SUCCESS" {
			sub, err = scanSubscription(db.tx.QueryRow("SELECT "+subscriptionColumns+" FROM subscriptions WHERE payment_id=?", id))
			return err
		}
		if p.Status != "PENDING" {
			return ErrForbidden
		}
		var n int
		if db.tx.QueryRow("SELECT count(*) FROM payment_events WHERE provider=? AND event_id=?", provider, event).Scan(&n) != nil {
			return ErrStorage
		}
		if n != 0 {
			return ErrForbidden
		}
		now := time.Now().UTC()
		if _, err = db.tx.Exec("INSERT INTO payment_events(provider,event_id,payment_id,created_at) VALUES(?,?,?,?)", provider, event, id, stamp(now)); err != nil {
			return ErrStorage
		}
		if _, err = db.tx.Exec("UPDATE payments SET status='SUCCESS',verified_at=? WHERE id=? AND status='PENDING'", stamp(now), id); err != nil {
			return ErrStorage
		}
		sub, err = activateDB(db, p.UserID, p.Plan, p.Currency, p.Amount, p.ProviderReference, p.ID, now)
		return err
	})
	return sub, err
}
