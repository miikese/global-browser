package browser

import (
	"context"
	"sync"
)

// Open preserves a network-free worker for deterministic service/API tests.
func (Mock) Open(ctx context.Context, request Request) (Handle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &mockHandle{url: request.URL, done: make(chan struct{})}, nil
}

type mockHandle struct {
	url  string
	done chan struct{}
	once sync.Once
}

func (m *mockHandle) Frame(context.Context) (Frame, error) {
	return Frame{State: State{URL: m.url}}, nil
}
func (m *mockHandle) Control(_ context.Context, c Command) error { return c.Validate() }
func (m *mockHandle) Extract(context.Context) (Extracted, error) {
	return Extracted{URL: m.url, Title: "Example", Text: "Example page body used by deterministic tests."}, nil
}
func (m *mockHandle) Done() <-chan struct{} { return m.done }
func (m *mockHandle) Close() error          { m.once.Do(func() { close(m.done) }); return nil }
