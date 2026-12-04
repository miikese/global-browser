package accounts

import (
	"errors"
	"testing"
	"time"
)

func TestReserveAIDailyLimit(t *testing.T) {
	s, err := Open(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	password := testPassword(t)
	owner, err := s.CreateOwner("ai-owner@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReserveAI(owner.ID, 3); err != nil {
		t.Fatalf("first reserve: %v", err)
	}
	if err := s.ReserveAI(owner.ID, 3); err != nil {
		t.Fatalf("second reserve: %v", err)
	}
	if err := s.ReserveAI(owner.ID, 3); err != nil {
		t.Fatalf("third reserve: %v", err)
	}
	if err := s.ReserveAI(owner.ID, 3); !errors.Is(err, ErrAILimit) {
		t.Fatalf("fourth reserve: got %v, want ErrAILimit", err)
	}
	used, err := s.AIUsage(owner.ID)
	if err != nil || used != 3 {
		t.Fatalf("usage = %d, %v; want 3", used, err)
	}
	if err := s.ReserveAI(owner.ID, 0); !errors.Is(err, ErrAILimit) {
		t.Fatalf("zero limit: got %v, want ErrAILimit", err)
	}
	if err := s.ReserveAI("missing-user", 5); !errors.Is(err, ErrForbidden) {
		t.Fatalf("missing user: got %v, want ErrForbidden", err)
	}
}

func TestAIUsageMissingRowIsZero(t *testing.T) {
	s, err := Open(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	password := testPassword(t)
	owner, err := s.CreateOwner("ai-zero@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.AIUsage(owner.ID)
	if err != nil || used != 0 {
		t.Fatalf("usage = %d, %v; want 0", used, err)
	}
}
