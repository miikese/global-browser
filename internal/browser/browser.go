// Package browser defines the transport-independent browser worker boundary.
package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"global-browser/internal/routing"
)

type Request struct {
	URL       string
	Region    string
	GatewayID string
}

type Session struct {
	OwnerID      string         `json:"owner_id"`
	Unlimited    bool           `json:"unlimited"`
	Active       bool           `json:"active"`
	ClosedAt     *time.Time     `json:"closed_at,omitempty"`
	CloseReason  string         `json:"close_reason,omitempty"`
	Routing      routing.Status `json:"routing"`
	ID           string         `json:"id"`
	URL          string         `json:"url"`
	Region       string         `json:"region"`
	Status       string         `json:"status"`
	Mode         string         `json:"mode"`
	LastActivity time.Time      `json:"last_activity"`
	CreatedAt    time.Time      `json:"created_at"`
	Message      string         `json:"message"`
	AccessToken  string         `json:"access_token,omitempty"`
	ExpiresAt    time.Time      `json:"expires_at"`
	Width        int            `json:"width"`
	Height       int            `json:"height"`
}

// Provider receives validated requests. A real implementation must additionally
// enforce destination policy at connection time and isolate each browser worker.
type Provider interface {
	Create(context.Context, Request) (Session, error)
}

type Mock struct{}

// Create returns a receipt only: no process, socket, page load, or stored state.
func (Mock) Create(ctx context.Context, request Request) (Session, error) {
	if err := ctx.Err(); err != nil {
		return Session{}, err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Session{}, err
	}
	return Session{
		ID: hex.EncodeToString(id[:]), URL: request.URL, Region: request.Region,
		Status: "mock_ready", Mode: "mock", CreatedAt: time.Now().UTC(),
		Message: "Mock session created. No browser was launched and no traffic was routed through the selected country.",
	}, nil
}
