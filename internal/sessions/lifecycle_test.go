package sessions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/regions"
)

func testService(t *testing.T, opts Options) *Service {
	t.Helper()
	registry, err := regions.Load("../../configs/regions.json")
	if err != nil {
		t.Fatal(err)
	}
	service := New(registry, validatorStub{}, browser.Mock{}, opts)
	t.Cleanup(service.Close)
	return service
}
func TestOwnershipCapacityAndCleanup(t *testing.T) {
	service := testService(t, Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1})
	session, err := service.Create(context.Background(), "input", "US")
	if err != nil {
		t.Fatal(err)
	}
	if len(session.AccessToken) != 64 || session.ExpiresAt.IsZero() {
		t.Fatal("missing ownership token or expiry")
	}
	if _, err := service.Get(session.ID, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal("unauthorized read")
	}
	if err := service.Delete(session.ID, "wrong"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("unauthorized deletion")
	}
	metadata, err := service.Get(session.ID, session.AccessToken)
	if err != nil || metadata.AccessToken != "" {
		t.Fatal("metadata leaked token")
	}
	if _, err := service.Create(context.Background(), "input", "US"); !errors.Is(err, ErrCapacity) {
		t.Fatal("capacity not enforced")
	}
	lease, err := service.Acquire(session.ID, session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Acquire(session.ID, session.AccessToken); !errors.Is(err, ErrConnected) {
		t.Fatal("duplicate controller accepted")
	}
	service.Release(lease)
	if _, err := service.Acquire(session.ID, session.AccessToken); err != nil {
		t.Fatal("reconnection failed")
	}
	if err := service.Delete(session.ID, session.AccessToken); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Handle.Done():
	default:
		t.Fatal("browser was not closed")
	}
	if service.Reason(lease) != "ended" {
		t.Fatal("incorrect termination reason")
	}
	if _, err := service.Get(session.ID, session.AccessToken); !errors.Is(err, ErrUnavailable) {
		t.Fatal("closed session remains readable")
	}
	if _, err := service.Create(context.Background(), "input", "US"); err != nil {
		t.Fatal("slot not released", err)
	}
}
func TestTimeoutAndDisconnectedSessions(t *testing.T) {
	for _, tc := range []struct {
		name                string
		timeout, disconnect time.Duration
		connect             bool
		reason              string
	}{
		{"absolute expiry", 40 * time.Millisecond, time.Second, true, "expired"},
		{"abandoned session", time.Second, 40 * time.Millisecond, false, "disconnected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := testService(t, Options{Timeout: tc.timeout, DisconnectTimeout: tc.disconnect, MaxSessions: 1})
			session, err := service.Create(context.Background(), "input", "US")
			if err != nil {
				t.Fatal(err)
			}
			lease, err := service.Acquire(session.ID, session.AccessToken)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.connect {
				service.Release(lease)
			}
			select {
			case <-lease.Done():
			case <-time.After(time.Second):
				t.Fatal("cleanup did not happen")
			}
			if service.Reason(lease) != tc.reason {
				t.Fatalf("reason: %s", service.Reason(lease))
			}
		})
	}
}
func TestConcurrentCreationNeverExceedsLimit(t *testing.T) {
	service := testService(t, Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 2})
	var wg sync.WaitGroup
	successes := make(chan browser.Session, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session, err := service.Create(context.Background(), "input", "US")
			if err == nil {
				successes <- session
			} else if !errors.Is(err, ErrCapacity) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(successes)
	if len(successes) != 2 {
		t.Fatalf("created %d sessions", len(successes))
	}
	var first, second browser.Session
	first = <-successes
	second = <-successes
	if _, err := service.Acquire(first.ID, second.AccessToken); !errors.Is(err, ErrUnavailable) {
		t.Fatal("cross-session token accepted")
	}
}

func TestCrashAndShutdownReleaseWorkers(t *testing.T) {
	for _, crash := range []bool{false, true} {
		service := testService(t, Options{Timeout: time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 1})
		session, err := service.Create(context.Background(), "input", "US")
		if err != nil {
			t.Fatal(err)
		}
		entry, err := service.Acquire(session.ID, session.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		if crash {
			entry.Handle.Close()
		} else {
			service.Close()
		}
		select {
		case <-entry.Done():
		case <-time.After(time.Second):
			t.Fatal("session survived worker shutdown")
		}
		expected := "server_stopped"
		if crash {
			expected = "crashed"
		}
		if service.Reason(entry) != expected {
			t.Fatalf("reason: %s", service.Reason(entry))
		}
	}
}
