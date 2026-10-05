package sessions

import (
	"context"
	"errors"
	"testing"
	"time"

	"global-browser/internal/browser"
)

func TestFourSessionsFifthRejectedAndExpiryReleasesCapacity(t *testing.T) {
	service := testService(t, Options{Timeout: 200 * time.Millisecond, DisconnectTimeout: time.Minute, MaxSessions: 4})
	var active []browser.Session
	for i := 0; i < 4; i++ {
		session, err := service.Create(context.Background(), "input", "US")
		if err != nil {
			t.Fatal("four-session limit", err)
		}
		active = append(active, session)
	}
	if _, err := service.Create(context.Background(), "input", "US"); !errors.Is(err, ErrCapacity) {
		t.Fatal("fifth session accepted", err)
	}
	if err := service.Delete(active[0].ID, active[0].AccessToken); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(context.Background(), "input", "US"); err != nil {
		t.Fatal("End Session did not release capacity", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := service.Create(context.Background(), "input", "US"); err == nil {
			return
		} else if !errors.Is(err, ErrCapacity) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expiry did not release capacity")
}
