package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"testing"
	"time"

	"global-browser/internal/accounts"
)

type verifiedProvider struct {
	confirmation Confirmation
	signed       bool
}

func (*verifiedProvider) Name() string { return "test-provider" }
func (p *verifiedProvider) InitializePayment(_ context.Context, i Intent) (Initialization, error) {
	p.confirmation = Confirmation{PaymentID: i.ID, Reference: "provider-" + i.ID, EventID: "event-" + i.ID, Currency: i.Currency, Amount: i.Amount}
	return Initialization{Reference: p.confirmation.Reference, HostedURL: "https://payments.example.test/hosted"}, nil
}
func (p *verifiedProvider) VerifyPayment(context.Context, string) (Confirmation, error) {
	return p.confirmation, nil
}
func (p *verifiedProvider) HandleWebhook(context.Context, http.Header, []byte) (Confirmation, error) {
	if !p.signed {
		return Confirmation{}, ErrUnverified
	}
	c := p.confirmation
	c.Verified = true
	c.Success = true
	return c, nil
}
func (*verifiedProvider) Refund(context.Context, RefundRequest) error { return ErrUnverified }
func TestPaymentRequiresVerificationAndIdempotentSettlement(t *testing.T) {
	s, err := accounts.Open(t.TempDir(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var secret [24]byte
	if _, err := rand.Read(secret[:]); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(secret[:])
	owner, err := s.CreateOwner(accounts.DefaultOwnerEmail, password)
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.Signup("payments@example.com", password, password)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.SavePlan(owner, "", accounts.Plan{Name: "Test", DurationDays: 7, BillingPeriod: "WEEKLY", Enabled: true, NGNPrice: 123456, USDPrice: 350, DailySessions: 4, SessionMinutes: 15, ConcurrentSessions: 1})
	if err != nil {
		t.Fatal(err)
	}
	provider := &verifiedProvider{}
	service := Service{Store: s, Provider: provider}
	ctx := context.Background()
	payment, _, err := service.InitializePayment(ctx, user.ID, plan.ID, "USD")
	if err != nil || payment.Amount != 350 || payment.Status != "PENDING" {
		t.Fatal("payment initialization failed", err)
	}
	if _, err = service.VerifyPayment(ctx, payment.ID); !errors.Is(err, ErrUnverified) {
		t.Fatal("unverified payment activated", err)
	}
	if _, err = service.HandleWebhook(ctx, nil, []byte("unsigned")); !errors.Is(err, ErrUnverified) {
		t.Fatal("unsigned webhook activated", err)
	}
	provider.confirmation.Verified = true
	provider.confirmation.Success = true
	provider.confirmation.Amount++
	if _, err = service.VerifyPayment(ctx, payment.ID); !errors.Is(err, accounts.ErrForbidden) {
		t.Fatal("incorrect amount accepted", err)
	}
	provider.confirmation.Amount--
	provider.confirmation.Currency = "NGN"
	if _, err = service.VerifyPayment(ctx, payment.ID); !errors.Is(err, accounts.ErrForbidden) {
		t.Fatal("incorrect currency accepted", err)
	}
	provider.confirmation.Currency = "USD"
	first, err := service.VerifyPayment(ctx, payment.ID)
	if err != nil {
		t.Fatal(err)
	}
	provider.signed = true
	second, err := service.HandleWebhook(ctx, nil, []byte("signed-fixture"))
	if err != nil || second.ID != first.ID {
		t.Fatal("webhook replay duplicated activation", err)
	}
	saved, err := s.Payment(payment.ID)
	if err != nil || saved.Status != "SUCCESS" || saved.VerifiedAt == nil {
		t.Fatal("verified record not saved", err)
	}
	a, err := s.Account(user.ID)
	if err != nil || len(a.Subscriptions) != 1 || !a.Entitlement.CanStart {
		t.Fatal("verified subscription wrong", err)
	}
}
