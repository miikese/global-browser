package sessions

import (
	"context"
	"errors"
	"testing"

	"global-browser/internal/browser"
	"global-browser/internal/regions"
	"global-browser/internal/security"
)

type validatorStub struct{ err error }

func (v validatorStub) Validate(context.Context, string) (string, error) {
	return "https://example.com/normalized", v.err
}

type providerSpy struct {
	request browser.Request
	called  bool
}

func (p *providerSpy) Open(ctx context.Context, req browser.Request) (browser.Handle, error) {
	p.called, p.request = true, req
	return (browser.Mock{}).Open(ctx, req)
}

func TestWorkerReceivesValidatedRequestAndConfiguredGateway(t *testing.T) {
	r, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	p := &providerSpy{}
	s := New(r, validatorStub{}, p)
	t.Cleanup(s.Close)
	if _, err := s.Create(context.Background(), "unvalidated input", " jp "); err != nil {
		t.Fatal(err)
	}
	if !p.called || p.request.URL != "https://example.com/normalized" || p.request.Region != "JP" || p.request.GatewayID != "gateway-c" {
		t.Fatalf("incorrect worker request: %+v", p.request)
	}
	for _, tc := range []struct {
		region          string
		validationError error
		want            error
	}{{"XX", nil, ErrRegion}, {"US", security.ErrBlocked, security.ErrBlocked}} {
		p := &providerSpy{}
		s := New(r, validatorStub{err: tc.validationError}, p)
		t.Cleanup(s.Close)
		if _, err := s.Create(context.Background(), "input", tc.region); !errors.Is(err, tc.want) || p.called {
			t.Fatalf("unsafe request reached provider or wrong error: called=%v err=%v", p.called, err)
		}
	}
}
