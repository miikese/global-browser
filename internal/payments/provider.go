// Package payments defines future provider integration. No provider is installed,
// no payment endpoint is exposed, and no recurring billing is implemented.
package payments

import (
	"context"
	"errors"
	"net/http"

	"global-browser/internal/accounts"
)

var ErrUnverified = errors.New("payment requires verified server-side confirmation")

type Intent struct {
	ID, UserID, PlanID, Currency string
	Amount                       int64
}
type Initialization struct{ Reference, HostedURL string }
type Confirmation struct {
	PaymentID, Reference, EventID, Currency string
	Amount                                  int64
	Verified, Success                       bool
}
type RefundRequest struct {
	Reference, Currency, IdempotencyKey string
	Amount                              int64
}
type PaymentProvider interface {
	Name() string
	InitializePayment(context.Context, Intent) (Initialization, error)
	VerifyPayment(context.Context, string) (Confirmation, error)
	// Implementations MUST validate the signature against the exact raw body,
	// reject replay outside their allowed timestamp, and return Verified=true
	// only for a signed successful event. Secrets are loaded from the environment.
	HandleWebhook(context.Context, http.Header, []byte) (Confirmation, error)
	Refund(context.Context, RefundRequest) error
}
type Service struct {
	Store    *accounts.Store
	Provider PaymentProvider
}

func (s Service) InitializePayment(ctx context.Context, userID, planID, currency string) (accounts.Payment, Initialization, error) {
	if s.Provider == nil || s.Store == nil {
		return accounts.Payment{}, Initialization{}, ErrUnverified
	}
	p, err := s.Store.CreatePayment(userID, planID, s.Provider.Name(), currency)
	if err != nil {
		return p, Initialization{}, err
	}
	initialized, err := s.Provider.InitializePayment(ctx, Intent{ID: p.ID, UserID: p.UserID, PlanID: p.PlanID, Currency: p.Currency, Amount: p.Amount})
	if err != nil {
		return p, initialized, err
	}
	if err = s.Store.SetPaymentReference(p.ID, initialized.Reference); err != nil {
		return p, Initialization{}, err
	}
	p.ProviderReference = initialized.Reference
	return p, initialized, nil
}
func (s Service) settle(c Confirmation) (accounts.Subscription, error) {
	if !c.Verified || !c.Success || s.Provider == nil || s.Store == nil {
		return accounts.Subscription{}, ErrUnverified
	}
	return s.Store.SettlePayment(c.PaymentID, s.Provider.Name(), c.Reference, c.EventID, c.Amount, c.Currency)
}
func (s Service) VerifyPayment(ctx context.Context, paymentID string) (accounts.Subscription, error) {
	if s.Provider == nil || s.Store == nil {
		return accounts.Subscription{}, ErrUnverified
	}
	p, err := s.Store.Payment(paymentID)
	if err != nil {
		return accounts.Subscription{}, err
	}
	if p.Provider != s.Provider.Name() {
		return accounts.Subscription{}, ErrUnverified
	}
	c, err := s.Provider.VerifyPayment(ctx, p.ProviderReference)
	if err != nil {
		return accounts.Subscription{}, err
	}
	if c.PaymentID != paymentID {
		return accounts.Subscription{}, ErrUnverified
	}
	return s.settle(c)
}
func (s Service) HandleWebhook(ctx context.Context, headers http.Header, raw []byte) (accounts.Subscription, error) {
	if s.Provider == nil || s.Store == nil || len(raw) > 65536 {
		return accounts.Subscription{}, ErrUnverified
	}
	c, err := s.Provider.HandleWebhook(ctx, headers, raw)
	if err != nil {
		return accounts.Subscription{}, err
	}
	return s.settle(c)
}
