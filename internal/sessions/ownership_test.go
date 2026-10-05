package sessions

import (
	"context"
	"testing"
	"time"
)

func TestOwnerBypassesUserExpiryButObeysLoginLifetime(t *testing.T) {
	s := testService(t, Options{Timeout: 50 * time.Millisecond, DisconnectTimeout: time.Second, MaxSessions: 1, MaxGlobalSessions: 3})
	auth, revoke := context.WithCancel(context.Background())
	defer revoke()
	normal, err := s.CreateForUser(context.Background(), "input", "US", "user", false, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	owner, err := s.CreateForUser(context.Background(), "input", "JP", "owner", true, auth)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.AcquireOwned(normal.ID, normal.AccessToken, "user")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Release(entry)
	select {
	case <-entry.Done():
	case <-time.After(time.Second):
		t.Fatal("normal session did not expire")
	}
	ownerEntry, err := s.AcquireOwned(owner.ID, owner.AccessToken, "owner")
	if err != nil {
		t.Fatal("owner expired with normal-user deadline", err)
	}
	defer s.Release(ownerEntry)
	revoke()
	select {
	case <-ownerEntry.Done():
	case <-time.After(time.Second):
		t.Fatal("owner bypassed login revocation")
	}
}
