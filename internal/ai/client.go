// Package ai is a server-side OpenAI-compatible chat client. API keys never
// reach the frontend, logs or API responses.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("the AI service is temporarily unavailable")
	ErrRateLimited = errors.New("the AI service is busy; try again shortly")
	ErrInvalid     = errors.New("the AI service returned an unexpected response")
)

const maxResponseBytes = 256 << 10

type Client struct {
	baseURL   string
	model     string
	apiKey    string
	maxTokens int
	http      *http.Client
}

// New requires a validated base URL from config. apiKey may be empty for
// local OpenAI-compatible servers that do not require authentication.
func New(baseURL, model, apiKey string, maxTokens int, timeout time.Duration) *Client {
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		model:     model,
		apiKey:    apiKey,
		maxTokens: maxTokens,
		http:      &http.Client{Timeout: timeout},
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model     string    `json:"model"`
	Messages  []message `json:"messages"`
	MaxTokens int       `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete sends a grounded completion request. system and user are prompts;
// the caller supplies already-extracted page text, never raw cookies or secrets.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []message{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		MaxTokens: c.maxTokens,
	})
	if err != nil {
		return "", ErrInvalid
	}
	endpoint := c.baseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return "", ErrUnavailable
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return "", ErrUnavailable
	}
	// Provider error bodies may echo request details; never forward them.
	if response.StatusCode == http.StatusTooManyRequests {
		return "", ErrRateLimited
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", ErrUnavailable
	}
	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", ErrInvalid
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", ErrInvalid
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

// Model is reported to clients for transparency; it never includes the key.
func (c *Client) Model() string { return c.model }

// Healthy probes the provider with a minimal request. Errors stay generic.
func (c *Client) Healthy(ctx context.Context) error {
	_, err := c.Complete(ctx, "Reply with the single word ok.", "ping")
	if err != nil {
		return fmt.Errorf("ai provider: %w", err)
	}
	return nil
}
