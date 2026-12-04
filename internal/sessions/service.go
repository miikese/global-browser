// Package sessions owns session identity, authorization, capacity and cleanup.
package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"global-browser/internal/browser"
	"global-browser/internal/regions"

	"global-browser/internal/routing"
)

var (
	ErrRegion      = errors.New("select an enabled region from the available regions")
	ErrCapacity    = errors.New("all browser slots are in use; end a session or try again later")
	ErrUnavailable = errors.New("session is unavailable or its access token is invalid")
	ErrConnected   = errors.New("this session already has a connected controller")
)

type URLValidator interface {
	Validate(context.Context, string) (string, error)
}
type Options struct {
	Timeout, DisconnectTimeout time.Duration
	MaxSessions                int
	MaxGlobalSessions          int
	RoutingMode                string
}
type Service struct {
	regions       *regions.Registry
	validator     URLValidator
	worker        browser.Worker
	options       Options
	ctx           context.Context
	cancel        context.CancelFunc
	mu            sync.Mutex
	entries       map[string]*Entry
	pending       int
	pendingOwners map[string]int
	history       []browser.Session
	wg            sync.WaitGroup
	onClose       func(string)
	routeHealth   map[string]RouteHealth
}

type RouteHealth struct {
	Region    string     `json:"region"`
	Status    string     `json:"status"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

// Policy is calculated by the account store. It can only tighten ordinary
// infrastructure limits; global capacity and destination checks remain intact.
type Policy struct {
	Timeout     time.Duration
	Concurrent  int
	AccessUntil *time.Time
}

// Entry is a lease for the authenticated controller. Metadata is immutable.
type Entry struct {
	Session        browser.Session
	Handle         browser.Handle
	tokenHash      [32]byte
	done           chan struct{}
	cancel         context.CancelFunc
	connected      bool
	lastActivity   time.Time
	disconnectedAt time.Time
	reason         string // protected by Service.mu
}

func (e *Entry) Done() <-chan struct{} { return e.done }

func New(registry *regions.Registry, validator URLValidator, worker browser.Worker, options ...Options) *Service {
	opts := Options{Timeout: 15 * time.Minute, DisconnectTimeout: time.Minute, MaxSessions: 4}
	if len(options) > 0 {
		opts = options[0]
	}
	if opts.Timeout <= 0 || opts.DisconnectTimeout <= 0 || opts.MaxSessions <= 0 {
		panic("invalid session options")
	}
	if opts.MaxGlobalSessions <= 0 {
		opts.MaxGlobalSessions = opts.MaxSessions
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{regions: registry, validator: validator, worker: worker, options: opts, ctx: ctx, cancel: cancel, entries: make(map[string]*Entry), pendingOwners: make(map[string]int), routeHealth: make(map[string]RouteHealth)}
}

func (s *Service) Create(ctx context.Context, rawURL, code string) (browser.Session, error) {
	return s.CreateForUser(ctx, rawURL, code, "", false, nil)
}

// HTTP callers must provide the authenticated owner. Legacy Create is used by
// internal worker/lifecycle tests only; the API has no anonymous creation path.
func (s *Service) CreateForUser(ctx context.Context, rawURL, code, owner string, unlimited bool, authLife context.Context) (browser.Session, error) {
	return s.CreateWithPolicy(ctx, rawURL, code, owner, unlimited, authLife, Policy{})
}
func (s *Service) CreateWithPolicy(ctx context.Context, rawURL, code, owner string, unlimited bool, authLife context.Context, policy Policy) (browser.Session, error) {
	region, ok := s.regions.Enabled(strings.ToUpper(strings.TrimSpace(code)))
	if !ok {
		return browser.Session{}, ErrRegion
	}
	if !s.regionAvailable(region) {
		return browser.Session{}, routing.ErrUnavailable
	}
	validated, err := s.validator.Validate(ctx, rawURL)
	if err != nil {
		return browser.Session{}, err
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		return browser.Session{}, ErrUnavailable
	}
	owned := s.pendingOwners[owner]
	for _, entry := range s.entries {
		if entry.Session.OwnerID == owner {
			owned++
		}
	}
	concurrent := s.options.MaxSessions
	if policy.Concurrent > 0 {
		concurrent = min(concurrent, policy.Concurrent)
	}
	if len(s.entries)+s.pending >= s.options.MaxGlobalSessions || !unlimited && owned >= concurrent {
		s.mu.Unlock()
		return browser.Session{}, ErrCapacity
	}
	s.pending++
	s.pendingOwners[owner]++
	s.wg.Add(1)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.pending--
		s.pendingOwners[owner]--
		if s.pendingOwners[owner] == 0 {
			delete(s.pendingOwners, owner)
		}
		s.mu.Unlock()
		s.wg.Done()
	}()
	id, err := randomHex(16)
	if err != nil {
		return browser.Session{}, err
	}
	token, err := randomHex(32)
	if err != nil {
		return browser.Session{}, err
	}
	created := time.Now().UTC()
	var life context.Context
	var cancel context.CancelFunc
	timeout := s.options.Timeout
	if policy.Timeout > 0 {
		timeout = min(timeout, policy.Timeout)
	}
	expires := created.Add(timeout)
	if policy.AccessUntil != nil && policy.AccessUntil.Before(expires) {
		expires = *policy.AccessUntil
	}
	if unlimited {
		life, cancel = context.WithCancel(s.ctx)
		expires = time.Time{}
	} else {
		life, cancel = context.WithDeadline(s.ctx, expires)
	}
	if authLife != nil {
		stopAuth := context.AfterFunc(authLife, cancel)
		baseCancel := cancel
		cancel = func() { stopAuth(); baseCancel() }
	}
	stop := context.AfterFunc(ctx, cancel)
	handle, err := s.worker.Open(life, browser.Request{URL: validated, Region: region.Code, GatewayID: region.GatewayID})
	stop()
	if err != nil {
		cancel()
		if errors.Is(err, routing.ErrAuthentication) || errors.Is(err, routing.ErrVerification) || errors.Is(err, routing.ErrUnavailable) || errors.Is(err, routing.ErrConnection) {
			s.recordRouteHealth(region.Code, "Routing verification failed")
		}
		slog.Warn("session launch or routing failure", "region", region.Code)
		return browser.Session{}, err
	}
	if ctx.Err() != nil || life.Err() != nil {
		cancel()
		_ = handle.Close()
		return browser.Session{}, ErrUnavailable
	}
	session := browser.Session{OwnerID: owner, Unlimited: unlimited, Active: true, ID: id, URL: validated, Region: region.Code, Status: "ready", Mode: "local", CreatedAt: created, LastActivity: created, ExpiresAt: expires, Width: browser.Width, Height: browser.Height, Message: routing.LocalMessage}
	session.Routing = routing.Status{Mode: "local", Status: "local"}
	if routed, ok := handle.(interface{ RoutingStatus() routing.Status }); ok {
		session.Routing = routed.RoutingStatus()
		session.Mode = session.Routing.Mode
	}
	if session.Mode != s.Mode() || s.Mode() == "local" && (session.Routing.Status != "local" || session.Routing.ProxyConfigured) || s.Mode() != "local" && (session.Routing.Status != "verified" || session.Routing.Region != region.Code || session.Routing.IP == "" || !session.Routing.ProxyConfigured || session.Routing.VerifiedBy != "chromium") {
		cancel()
		_ = handle.Close()
		return browser.Session{}, routing.ErrVerification
	}
	if session.Routing.Status == "verified" {
		label := "Provider"
		if session.Mode == "webshare" {
			label = "Webshare"
		}
		session.Message = label + " routing — " + session.Routing.Region + " verified"
		s.recordRouteHealth(region.Code, "Verified")
	}
	slog.Info("session created", "id", id, "region", region.Code, "routing", session.Routing.Status)
	entry := &Entry{lastActivity: created, Session: session, Handle: handle, tokenHash: sha256.Sum256([]byte(token)), done: make(chan struct{}), cancel: cancel, disconnectedAt: time.Now()}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		cancel()
		_ = handle.Close()
		return browser.Session{}, ErrUnavailable
	}
	s.entries[id] = entry
	s.wg.Add(1)
	s.mu.Unlock()
	go s.watch(life, entry)
	session.AccessToken = token // Only returned on creation; never retained in plaintext.
	return session, nil
}

func (s *Service) regionAvailable(region regions.Region) bool {
	if available, ok := s.worker.(interface{ RegionAvailable(string, string) bool }); ok {
		return region.Enabled && available.RegionAvailable(region.Code, region.GatewayID)
	}
	return region.Enabled
}

func (s *Service) Regions() []regions.Region {
	entries := s.regions.All()
	for i := range entries {
		entries[i].Enabled = s.regionAvailable(entries[i])
	}
	return entries
}

func (s *Service) watch(ctx context.Context, entry *Entry) {
	defer s.wg.Done()
	interval := max(time.Millisecond, min(time.Second, s.options.DisconnectTimeout/2))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			reason := "expired"
			if errors.Is(ctx.Err(), context.Canceled) {
				reason = "account_closed"
			}
			if s.ctx.Err() != nil {
				reason = "server_stopped"
			}
			s.remove(entry, reason)
			return
		case <-entry.Handle.Done():
			s.remove(entry, "crashed")
			return
		case <-entry.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			stale := !entry.connected && time.Since(entry.disconnectedAt) >= s.options.DisconnectTimeout
			s.mu.Unlock()
			if stale {
				s.remove(entry, "disconnected")
				return
			}
		}
	}
}

func (s *Service) authorized(id, token string) (*Entry, error) {
	entry, ok := s.entries[id]
	hash := sha256.Sum256([]byte(token))
	if !ok || len(token) != 64 || subtle.ConstantTimeCompare(hash[:], entry.tokenHash[:]) != 1 || !entry.Session.Unlimited && !time.Now().Before(entry.Session.ExpiresAt) {
		return nil, ErrUnavailable
	}
	select {
	case <-entry.done:
		return nil, ErrUnavailable
	default:
	}
	return entry, nil
}
func (s *Service) Get(id, token string) (browser.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.authorized(id, token)
	if err != nil {
		return browser.Session{}, err
	}
	metadata := entry.Session
	metadata.LastActivity = entry.lastActivity
	return metadata, nil
}
func (s *Service) Acquire(id, token string) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.authorized(id, token)
	if err != nil {
		return nil, err
	}
	if entry.connected {
		return nil, ErrConnected
	}
	entry.connected = true
	entry.lastActivity = time.Now().UTC()
	return entry, nil
}
func (s *Service) Release(entry *Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.connected = false
	entry.disconnectedAt = time.Now()
}
func (s *Service) Reason(entry *Entry) string { s.mu.Lock(); defer s.mu.Unlock(); return entry.reason }
func (s *Service) Delete(id, token string) error {
	s.mu.Lock()
	entry, err := s.authorized(id, token)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.remove(entry, "ended")
	return nil
}
func (s *Service) remove(entry *Entry, reason string) {
	s.mu.Lock()
	if _, ok := s.entries[entry.Session.ID]; !ok {
		s.mu.Unlock()
		return
	}
	// Keep the slot occupied until the browser process has actually stopped.
	select {
	case <-entry.done:
		s.mu.Unlock()
		return
	default:
		s.wg.Add(1)
		entry.reason = reason
		close(entry.done)
	}
	s.mu.Unlock()
	defer s.wg.Done()
	slog.Info("session closed", "id", entry.Session.ID, "reason", reason)
	entry.cancel()
	_ = entry.Handle.Close()
	s.mu.Lock()
	closed := entry.Session
	now := time.Now().UTC()
	closed.Active, closed.Status, closed.CloseReason, closed.ClosedAt = false, "closed", reason, &now
	closed.URL, closed.Message = "", "" // The admin history does not retain visited URLs.
	s.history = append(s.history, closed)
	if len(s.history) > 1000 {
		s.history = append([]browser.Session(nil), s.history[len(s.history)-1000:]...)
	}
	delete(s.entries, entry.Session.ID)
	onClose := s.onClose
	s.mu.Unlock()
	if onClose != nil {
		onClose(entry.Session.ID)
	}
}

func (s *Service) SetOnClose(fn func(string)) { s.mu.Lock(); defer s.mu.Unlock(); s.onClose = fn }

func (s *Service) GetOwned(id, token, owner string) (browser.Session, error) {
	metadata, err := s.Get(id, token)
	if err != nil || metadata.OwnerID != owner {
		return browser.Session{}, ErrUnavailable
	}
	return metadata, nil
}

// ExtractOwned returns bounded visible text from the owner's live session.
// It authorizes exactly like GetOwned and never bypasses the worker boundary.
func (s *Service) ExtractOwned(ctx context.Context, id, token, owner string) (browser.Extracted, error) {
	s.mu.Lock()
	entry, err := s.authorized(id, token)
	if err != nil || entry.Session.OwnerID != owner {
		s.mu.Unlock()
		return browser.Extracted{}, ErrUnavailable
	}
	extractor, ok := entry.Handle.(browser.Extractor)
	if !ok {
		s.mu.Unlock()
		return browser.Extracted{}, ErrUnavailable
	}
	s.mu.Unlock()
	return extractor.Extract(ctx)
}
func (s *Service) AcquireOwned(id, token, owner string) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.authorized(id, token)
	if err != nil || entry.Session.OwnerID != owner {
		return nil, ErrUnavailable
	}
	if entry.connected {
		return nil, ErrConnected
	}
	entry.connected = true
	entry.lastActivity = time.Now().UTC()
	return entry, nil
}
func (s *Service) DeleteOwned(id, token, owner string) error {
	if _, err := s.GetOwned(id, token, owner); err != nil {
		return err
	}
	return s.Delete(id, token)
}
func (s *Service) EndUser(owner string) {
	s.mu.Lock()
	var entries []*Entry
	for _, entry := range s.entries {
		if entry.Session.OwnerID == owner {
			entries = append(entries, entry)
		}
	}
	s.mu.Unlock()
	for _, entry := range entries {
		s.remove(entry, "account_closed")
	}
}
func (s *Service) AdminSessions() []browser.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := append([]browser.Session(nil), s.history...)
	for _, entry := range s.entries {
		metadata := entry.Session
		metadata.URL, metadata.Message = "", ""
		metadata.LastActivity = entry.lastActivity
		metadata.Status = "active"
		result = append(result, metadata)
	}
	return result
}
func (s *Service) Terminate(id string) error {
	s.mu.Lock()
	entry, ok := s.entries[id]
	s.mu.Unlock()
	if !ok {
		return ErrUnavailable
	}
	s.remove(entry, "admin_ended")
	return nil
}
func (s *Service) Control(ctx context.Context, entry *Entry, command browser.Command) error {
	if err := command.Validate(); err != nil {
		return err
	}
	select {
	case <-entry.done:
		return ErrUnavailable
	default:
	}
	if command.Type == "navigate" {
		validated, err := s.validator.Validate(ctx, command.URL)
		if err != nil {
			return err
		}
		command.URL = validated
	}
	s.mu.Lock()
	entry.lastActivity = time.Now().UTC()
	s.mu.Unlock()
	err := entry.Handle.Control(ctx, command)
	if err != nil && (command.Type == "navigate" || command.Type == "reload" || command.Type == "back" || command.Type == "forward") {
		slog.Warn("navigation failure", "id", entry.Session.ID)
	}
	return err
}
func (s *Service) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

// Context lets upgraded connections observe shutdown before authentication.
func (s *Service) Context() context.Context { return s.ctx }
func (s *Service) Limits() map[string]int {
	return map[string]int{"per_user": s.options.MaxSessions, "global": s.options.MaxGlobalSessions}
}
func randomHex(size int) (string, error) {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func (s *Service) Mode() string {
	if s.options.RoutingMode == "provider" || s.options.RoutingMode == "webshare" {
		return s.options.RoutingMode
	}
	return "local"
}

func (s *Service) recordRouteHealth(region, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	s.routeHealth[region] = RouteHealth{Region: region, Status: status, CheckedAt: &now}
}
func (s *Service) RouteHealth() []RouteHealth {
	regions := s.Regions()
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []RouteHealth{}
	for _, region := range regions {
		health, ok := s.routeHealth[region.Code]
		if !ok {
			health = RouteHealth{Region: region.Code, Status: "Configured; not checked since server restart"}
			if !region.Enabled {
				health.Status = "Not configured"
			}
			if s.Mode() == "local" {
				health.Status = "Local routing; geographic egress unverified"
			}
		}
		result = append(result, health)
	}
	return result
}
