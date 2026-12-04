package browser

import (
	"context"
	"errors"
	"math"
)

const Width = 1280
const Height = 800

// Worker can later launch a browser on a remote worker without changing the API.
type Worker interface {
	Open(context.Context, Request) (Handle, error)
}
type Handle interface {
	Frame(context.Context) (Frame, error)
	Control(context.Context, Command) error
	Done() <-chan struct{}
	Close() error
}

// Extracted is the allowlisted page text that crosses the worker boundary for
// AI summarization. It never includes HTML, cookies, headers or credentials.
type Extracted struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Extractor is an optional Handle capability. AI endpoints type-assert for it;
// handles without it report the session as unavailable for extraction.
type Extractor interface {
	Extract(context.Context) (Extracted, error)
}

type State struct {
	URL         string       `json:"url"`
	Title       string       `json:"title"`
	Loading     bool         `json:"loading"`
	Error       string       `json:"error,omitempty"`
	ErrorCode   string       `json:"error_code,omitempty"`
	TabCount    int          `json:"tab_count,omitempty"`
	CanCloseTab bool         `json:"can_close_tab,omitempty"`
	Notice      string       `json:"notice,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// Diagnostics deliberately omit URLs, query strings, request/response bodies,
// console text, cookies and credentials. They are ephemeral and bounded.
type Diagnostic struct {
	Category string `json:"category"`
	Resource string `json:"resource"`
	Status   int    `json:"status,omitempty"`
}
type Frame struct {
	Image []byte `json:"image"`
	State State  `json:"state"`
}
type Command struct {
	Type      string  `json:"type"`
	URL       string  `json:"url,omitempty"`
	X         float64 `json:"x,omitempty"`
	Y         float64 `json:"y,omitempty"`
	DeltaX    float64 `json:"delta_x,omitempty"`
	DeltaY    float64 `json:"delta_y,omitempty"`
	Button    string  `json:"button,omitempty"`
	Key       string  `json:"key,omitempty"`
	Code      string  `json:"code,omitempty"`
	Text      string  `json:"text,omitempty"`
	Modifiers int64   `json:"modifiers,omitempty"`
}

var ErrCommand = errors.New("unsupported or invalid browser command")

var ErrNavigation = errors.New("navigation failed; the website may be unavailable or blocked")

// NavigationError describes a destination failure, never a routing verdict.
type NavigationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *NavigationError) Error() string { return e.Message }
func (e *NavigationError) Unwrap() error { return ErrNavigation }

func (c Command) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if c.Modifiers < 0 || c.Modifiers > 15 {
		return ErrCommand
	}
	switch c.Type {
	case "navigate":
		if len(c.URL) == 0 || len(c.URL) > 2048 {
			return ErrCommand
		}
	case "back", "forward", "reload", "tab_next", "tab_close":
	case "mousemove", "mousedown", "mouseup", "scroll":
		if !finite(c.X) || !finite(c.Y) || c.X < 0 || c.X >= Width || c.Y < 0 || c.Y >= Height || !finite(c.DeltaX) || !finite(c.DeltaY) || math.Abs(c.DeltaX) > 2000 || math.Abs(c.DeltaY) > 2000 {
			return ErrCommand
		}
		if c.Button != "" && c.Button != "left" && c.Button != "middle" && c.Button != "right" {
			return ErrCommand
		}
	case "keydown", "keyup":
		if len(c.Key) == 0 || len(c.Key) > 64 || len(c.Code) > 64 {
			return ErrCommand
		}
	case "text":
		if len(c.Text) == 0 || len(c.Text) > 2048 {
			return ErrCommand
		}
	default:
		return ErrCommand
	}
	return nil
}
