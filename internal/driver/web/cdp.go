package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/elforama/testbuddy/internal/ci"
)

type cdp struct {
	ws      *websocket.Conn
	nextID  atomic.Int64
	mu      sync.Mutex
	pending map[int64]*pendingCall
	onEvent func(method string, params json.RawMessage, session string)
	onRaw   func(method string, params json.RawMessage, session, raw string)
	done    chan struct{}
	err     error

	tab      string
	gone     map[string]bool
	goneList []string
	awaiting bool
	tabMoved chan struct{}
}

type pendingCall struct {
	ch      chan cdpReply
	session string
}

const rootSession = "browser"

func (c *cdp) setTab(session string) {
	c.mu.Lock()
	c.tab = session
	c.awaiting = false
	c.wakeLocked()
	c.mu.Unlock()
}

func (c *cdp) wakeLocked() {
	if c.tabMoved != nil {
		close(c.tabMoved)
		c.tabMoved = nil
	}
}

func (c *cdp) tabSession() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tab
}

func (c *cdp) setAwaiting(on bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.awaiting != on {
		c.awaiting = on
		c.wakeLocked()
	}
}

const goneMax = 256

func (c *cdp) detached(session string) {
	if c == nil || session == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone == nil {
		c.gone = map[string]bool{}
	}
	if !c.gone[session] {
		c.gone[session] = true
		c.goneList = append(c.goneList, session)
	}
	for len(c.goneList) > goneMax {
		old := c.goneList[0]
		c.goneList = c.goneList[1:]
		if old != c.tab {
			delete(c.gone, old)
		}
	}
	for id, p := range c.pending {
		if p.session == session {
			p.ch <- cdpReply{Err: fmt.Errorf("%w (target detached)", errSessionGone)}
			delete(c.pending, id)
		}
	}
	if session == c.tab {
		c.wakeLocked()
	}
}

const writeTimeout = 10 * time.Second

var callTimeout = 30 * time.Second

var waitsOnNetwork = map[string]bool{"Page.navigate": true, "Page.reload": true, "Page.navigateToHistoryEntry": true}

var resendable = map[string]bool{"Page.getFrameTree": true, "Page.getLayoutMetrics": true, "Page.getNavigationHistory": true,
	"Page.captureScreenshot": true, "DOM.getDocument": true, "DOM.describeNode": true, "DOM.getBoxModel": true,
	"Accessibility.getFullAXTree": true}

func callLimit() time.Duration {
	if ci.On() {
		return 3 * callTimeout
	}
	return callTimeout
}

var errSessionGone = errors.New("the tab or frame closed")

var errNotDelivered = fmt.Errorf("%w (session not found)", errSessionGone)

const sessionNotFound = -32001

type cdpReply struct {
	Result json.RawMessage
	Err    error
}

func dialCDP(ctx context.Context, url string, onEvent func(string, json.RawMessage, string)) (*cdp, error) {
	return dial(ctx, url, onEvent, nil)
}

func dialTabs(ctx context.Context, url string, onRaw func(method string, params json.RawMessage, session, raw string)) (*cdp, error) {
	return dial(ctx, url, nil, onRaw)
}

func dial(ctx context.Context, url string, onEvent func(string, json.RawMessage, string),
	onRaw func(string, json.RawMessage, string, string)) (*cdp, error) {
	ws, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(64 << 20)
	c := &cdp{ws: ws, pending: map[int64]*pendingCall{}, onEvent: onEvent, onRaw: onRaw, done: make(chan struct{})}
	go c.readLoop()
	return c, nil
}

func (c *cdp) readLoop() {
	ctx := context.Background()
	var err error
	for {
		var data []byte
		_, data, err = c.ws.Read(ctx)
		if err != nil {
			break
		}
		var m struct {
			ID        int64           `json:"id"`
			Method    string          `json:"method"`
			SessionID string          `json:"sessionId"`
			Params    json.RawMessage `json:"params"`
			Result    json.RawMessage `json:"result"`
			Error     *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if m.ID != 0 {
			c.mu.Lock()
			p := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.mu.Unlock()
			if p != nil {
				r := cdpReply{Result: m.Result}
				if m.Error != nil {
					r.Err = fmt.Errorf("%s (%d)", m.Error.Message, m.Error.Code)
					if m.Error.Code == sessionNotFound {
						r.Err = fmt.Errorf("%s: %w", r.Err, errNotDelivered)
					}
				}
				p.ch <- r
			}
			continue
		}
		if m.Method != "" && (c.onEvent != nil || c.onRaw != nil) {
			session, raw := m.SessionID, m.SessionID
			if tab := c.tabSession(); tab != "" {
				switch session {
				case tab:
					session = ""
				case "":
					session, raw = rootSession, rootSession
				}
			}
			if c.onRaw != nil {
				c.onRaw(m.Method, m.Params, session, raw)
			} else {
				c.onEvent(m.Method, m.Params, session)
			}
		}
	}
	c.mu.Lock()
	c.err = err
	for id, p := range c.pending {
		p.ch <- cdpReply{Err: fmt.Errorf("browser connection closed: %v", err)}
		delete(c.pending, id)
	}
	c.wakeLocked()
	c.mu.Unlock()
	close(c.done)
}

func (c *cdp) call(ctx context.Context, method string, params any, out any) error {
	return c.callIn(ctx, "", method, params, out)
}

func (c *cdp) callIn(ctx context.Context, session, method string, params any, out any) error {
	if session != "" {
		return c.send(ctx, session, method, params)(out)
	}
	read := resendable[method] || ctx.Value(readCall{}) != nil
	for {
		tab, err := c.driven(ctx, method, read)
		if err != nil {
			return err
		}
		err = c.send(ctx, tab, method, params)(out)
		if !read || !errors.Is(err, errNotDelivered) || !c.leftTab(tab) {
			return err
		}
	}
}

type readCall struct{}

func reading(ctx context.Context) context.Context {
	return context.WithValue(ctx, readCall{}, true)
}

func (c *cdp) leftTab(tab string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err == nil && (c.tab != tab || c.gone[tab])
}

func (c *cdp) driven(ctx context.Context, method string, read bool) (string, error) {
	for {
		c.mu.Lock()
		tab, gone, awaiting, err := c.tab, c.gone[c.tab], c.awaiting, c.err
		if !gone || !awaiting || !read || err != nil {
			c.mu.Unlock()
			if gone && err == nil && awaiting {
				return "", fmt.Errorf("%s: %w: tb is going back to another tab", method, errSessionGone)
			}
			if gone && err == nil {
				return "", fmt.Errorf("%s: %w: no tab left to drive", method, errSessionGone)
			}
			if tab == "" {
				return rootSession, nil
			}
			return tab, nil
		}
		if c.tabMoved == nil {
			c.tabMoved = make(chan struct{})
		}
		moved := c.tabMoved
		c.mu.Unlock()
		select {
		case <-moved:
		case <-ctx.Done():
			return "", fmt.Errorf("%s: the tab tb drove closed and tb was not back on another tab: %w", method, ctx.Err())
		case <-time.After(callLimit()):
			return "", fmt.Errorf("%s: the tab tb drove closed and tb was not back on another tab in %v: %w", method, callLimit(), errSessionGone)
		}
	}
}

func (c *cdp) send(ctx context.Context, session, method string, params any) func(out any) error {
	failed := func(err error) func(any) error { return func(any) error { return err } }
	switch session {
	case rootSession:
		session = ""
	case "":
		session = c.tabSession()
	}
	id := c.nextID.Add(1)
	msg := map[string]any{"id": id, "method": method}
	if session != "" {
		msg["sessionId"] = session
	}
	if params != nil {
		msg["params"] = params
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return failed(err)
	}
	if err := ctx.Err(); err != nil {
		return failed(fmt.Errorf("%s: %w", method, err))
	}
	ch := make(chan cdpReply, 1)
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return failed(fmt.Errorf("browser connection closed: %v", c.err))
	}
	if c.gone[session] {
		c.mu.Unlock()
		return failed(fmt.Errorf("%s: %w", method, errNotDelivered))
	}
	c.pending[id] = &pendingCall{ch: ch, session: session}
	c.mu.Unlock()
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	err = c.ws.Write(wctx, websocket.MessageText, b)
	cancel()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return failed(err)
	}
	return func(out any) error {
		var limit <-chan time.Time
		if _, ok := ctx.Deadline(); !ok && !waitsOnNetwork[method] {
			t := time.NewTimer(callLimit())
			defer t.Stop()
			limit = t.C
		}
		select {
		case r := <-ch:
			if r.Err != nil {
				return fmt.Errorf("%s: %w", method, r.Err)
			}
			if out != nil && len(r.Result) > 0 {
				return json.Unmarshal(r.Result, out)
			}
			return nil
		case <-ctx.Done():
			c.forget(id)
			return fmt.Errorf("%s: %w", method, ctx.Err())
		case <-limit:
			c.forget(id)
			return fmt.Errorf("%s: no answer from Chrome in %v: %w", method, callLimit(), context.DeadlineExceeded)
		}
	}
}

func (c *cdp) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *cdp) close() { c.ws.Close(websocket.StatusNormalClosure, "") }

func (c *cdp) lost() error {
	if c == nil {
		return nil
	}
	select {
	case <-c.done:
	default:
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Errorf("browser connection closed: %v", c.err)
}
