package main

import (
	"os"
	"testing"
	"time"

	"global-browser/internal/accounts"
)

func TestStorageMaintenancePreservesOwner(t *testing.T) {
	t.Setenv("ACCOUNT_DATA_DIR", t.TempDir())
	if err := localMaintenance("--initialize-storage"); err != nil {
		t.Fatal(err)
	}
	s, err := accounts.Open(os.Getenv("ACCOUNT_DATA_DIR"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := s.CreateOwner("fixture-owner@example.test", "fixture-private-password")
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err = localMaintenance("--initialize-storage"); err != nil {
		t.Fatal(err)
	}
	s, err = accounts.Open(os.Getenv("ACCOUNT_DATA_DIR"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, preserved, err := s.Login(owner.Email, "fixture-private-password")
	if err != nil || preserved.ID != owner.ID || !preserved.ProtectedOwner || preserved.Role != accounts.SuperAdminRole {
		t.Fatalf("owner credentials or identity changed: %v", err)
	}
}
