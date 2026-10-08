package worker

import (
	"context"
	"net/http"
	"sync"
	"time"

	cd "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"global-browser/internal/browser"
)

// A bounded set of pages shares one session, profile, isolated network namespace
// and validated egress bridge. Popups retain their opener and cookie semantics.
type tabs struct {
	mu      sync.Mutex
	root    context.Context
	items   map[target.ID]*chromium
	order   []target.ID
	active  target.ID
	pending int
	opening map[target.ID]bool
}

func newTabs(root context.Context, first *chromium) *tabs {
	id := chromedp.FromContext(root).Target.TargetID
	m := &tabs{root: root, items: map[target.ID]*chromium{id: first}, order: []target.ID{id}, active: id, opening: map[target.ID]bool{}}
	m.listen(first)
	first.tabs = m
	return m
}

func (m *tabs) listen(c *chromium) {
	chromedp.ListenTarget(c.ctx, func(event any) {
		if attached, ok := event.(*target.EventAttachedToTarget); ok && attached.WaitingForDebugger && attached.TargetInfo.Type == "page" {
			go m.open(attached.TargetInfo)
		}
	})
}

func (m *tabs) open(info *target.Info) {
	m.mu.Lock()
	if m.items[info.TargetID] != nil || m.opening[info.TargetID] {
		m.mu.Unlock()
		return
	}
	_, hasOpener := m.items[info.OpenerID]
	if !hasOpener || len(m.items)+m.pending >= 4 {
		if c := m.items[m.active]; c != nil {
			c.mu.Lock()
			c.state.Notice = "A new window was blocked by the four-tab session limit or missing opener."
			c.mu.Unlock()
		}
		m.mu.Unlock()
		_ = target.CloseTarget(info.TargetID).Do(cdp.WithExecutor(m.root, chromedp.FromContext(m.root).Browser))
		return
	}
	m.pending++
	m.opening[info.TargetID] = true
	opener := m.items[info.OpenerID]
	m.mu.Unlock()
	ctx, cancel := chromedp.NewContext(m.root, chromedp.WithTargetID(info.TargetID))
	c := &chromium{ctx: ctx, timeout: opener.timeout, onCrash: cancel, closeTab: cancel, tabs: m, state: browser.State{URL: "about:blank"}}
	chromedp.ListenTarget(ctx, c.event)
	m.listen(c)
	deadline := time.AfterFunc(10*time.Second, cancel)
	err := chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(browser.Width, browser.Height, 1, false), network.Enable(), page.Enable(), fetch.Enable(), chromedp.ActionFunc(func(ctx context.Context) error {
		tree, err := page.GetFrameTree().Do(ctx)
		if err == nil {
			c.mu.Lock()
			c.mainFrame = tree.Frame.ID
			c.state.URL = tree.Frame.URL
			c.mu.Unlock()
		}
		return err
	}))
	deadline.Stop()
	m.mu.Lock()
	m.pending--
	delete(m.opening, info.TargetID)
	if err != nil || m.root.Err() != nil {
		m.mu.Unlock()
		cancel()
		return
	}
	m.items[info.TargetID] = c
	m.order = append(m.order, info.TargetID)
	m.active = info.TargetID
	m.mu.Unlock()
	// Popups keep Chromium's normal opener, cookie and same-origin semantics.
	// Their network is constrained by the existing namespace/egress boundary
	// from creation, including requests sent before the CDP attach completes.
	if err = chromedp.Run(ctx, runtime.RunIfWaitingForDebugger()); err != nil {
		cancel()
	}
	go func() { <-ctx.Done(); m.remove(info.TargetID); cancel() }()
}

func (m *tabs) remove(id target.ID) {
	m.mu.Lock()
	closed := m.items[id]
	delete(m.items, id)
	for i, other := range m.order {
		if other == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	if m.active == id && len(m.order) > 0 {
		m.active = m.order[len(m.order)-1]
	}
	m.mu.Unlock()
	// A remote window.close must also stop its attached controller. Do not
	// wait for CDP detach while inside the browser's synchronous event callback.
	if closed != nil && closed.closeTab != nil {
		go closed.closeTab()
	}
}

func (m *tabs) current() (*chromium, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.items[m.active], len(m.items)
}

func (m *tabs) frame(w http.ResponseWriter, r *http.Request) {
	c, count := m.current()
	if c == nil {
		http.Error(w, "frame unavailable", 503)
		return
	}
	c.mu.Lock()
	c.state.TabCount = count
	c.state.CanCloseTab = chromedp.FromContext(c.ctx).Target.TargetID != chromedp.FromContext(m.root).Target.TargetID
	c.mu.Unlock()
	c.frame(w, r)
}

func (m *tabs) control(w http.ResponseWriter, r *http.Request) {
	c, _ := m.current()
	if c == nil {
		http.Error(w, "browser unavailable", 503)
		return
	}
	c.control(w, r)
}

func (m *tabs) change(kind string) error {
	m.mu.Lock()
	if len(m.order) < 2 {
		m.mu.Unlock()
		return nil
	}
	if kind == "tab_next" {
		for i, id := range m.order {
			if id == m.active {
				m.active = m.order[(i+1)%len(m.order)]
				break
			}
		}
		m.mu.Unlock()
		return nil
	}
	id := m.active
	m.mu.Unlock()
	if id == chromedp.FromContext(m.root).Target.TargetID {
		return nil
	}
	return target.CloseTarget(id).Do(cdp.WithExecutor(m.root, chromedp.FromContext(m.root).Browser))
}

// Keep downloads denied browser-wide, including pages opened by the website.
func denyDownloads(ctx context.Context) error {
	return cd.SetDownloadBehavior(cd.SetDownloadBehaviorBehaviorDeny).Do(cdp.WithExecutor(ctx, chromedp.FromContext(ctx).Browser))
}
