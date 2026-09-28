package browser

import (
	"context"
	"errors"
	"testing"
)

func TestMockReceiptsAreDistinct(t *testing.T) {
	mock := Mock{}
	request := Request{URL: "https://example.com", Region: "JP", GatewayID: "gateway-c"}
	a, err := mock.Create(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	b, err := mock.Create(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 32 || a.ID == b.ID || a.Mode != "mock" || a.Status != "mock_ready" || a.URL != request.URL || a.Region != "JP" || a.CreatedAt.IsZero() || a.Message == "" {
		t.Fatalf("unexpected mock receipt: %+v", a)
	}
}

func TestMockCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Mock{}).Create(ctx, Request{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
