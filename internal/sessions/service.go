// Package sessions coordinates region selection, URL validation and the worker.
package sessions

import (
	"context"
	"errors"
	"strings"

	"global-browser/internal/browser"
	"global-browser/internal/regions"
)

var ErrRegion = errors.New("select an enabled region from the available regions")

type URLValidator interface {
	Validate(context.Context, string) (string, error)
}

type Service struct {
	regions   *regions.Registry
	validator URLValidator
	provider  browser.Provider
}

func New(registry *regions.Registry, validator URLValidator, provider browser.Provider) *Service {
	return &Service{regions: registry, validator: validator, provider: provider}
}

func (s *Service) Create(ctx context.Context, rawURL, code string) (browser.Session, error) {
	region, ok := s.regions.Enabled(strings.ToUpper(strings.TrimSpace(code)))
	if !ok {
		return browser.Session{}, ErrRegion
	}
	validated, err := s.validator.Validate(ctx, rawURL)
	if err != nil {
		return browser.Session{}, err
	}
	return s.provider.Create(ctx, browser.Request{URL: validated, Region: region.Code, GatewayID: region.GatewayID})
}
