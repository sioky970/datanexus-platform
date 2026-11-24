package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// PageState is the shared Chromium page shown by the browser toolbar.
type PageState struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

type cdpTarget struct {
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

const cdpHTTPBase = "http://127.0.0.1:9222"

func (m *Manager) targets(ctx context.Context) ([]cdpTarget, error) {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cdpHTTPBase+"/json/list", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cdp list: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cdp list: HTTP %d", resp.StatusCode)
	}
	var targets []cdpTarget
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return nil, fmt.Errorf("cdp list decode: %w", err)
	}
	return targets, nil
}

// PageState returns the current URL and title of the shared browser.
func (m *Manager) PageState(ctx context.Context) (PageState, error) {
	targets, err := m.targets(ctx)
	if err != nil {
		return PageState{}, err
	}
	if target := pickPage(targets); target != nil {
		return PageState{URL: target.URL, Title: target.Title}, nil
	}
	return PageState{}, fmt.Errorf("no page target for the shared browser")
}

// pickPage prefers a marketplace tab so toolbar actions and account switches do
// not replace a management UI tab that happens to be first in CDP's list.
func pickPage(targets []cdpTarget) *cdpTarget {
	var fallback *cdpTarget
	for i := range targets {
		target := &targets[i]
		if target.Type != "page" {
			continue
		}
		if isMarketplaceURL(target.URL) {
			return target
		}
		if fallback == nil {
			fallback = target
		}
	}
	return fallback
}

func isMarketplaceURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "jd.com" || strings.HasSuffix(host, ".jd.com") ||
		host == "jd.hk" || strings.HasSuffix(host, ".jd.hk")
}

func (m *Manager) call(ctx context.Context, method string, params any) error {
	_, err := m.callResult(ctx, method, params)
	return err
}

func (m *Manager) callResult(ctx context.Context, method string, params any) (json.RawMessage, error) {
	targets, err := m.targets(ctx)
	if err != nil {
		return nil, err
	}
	target := pickPage(targets)
	if target == nil {
		return nil, fmt.Errorf("no page target for the shared browser")
	}
	baseURL, err := url.Parse(cdpHTTPBase)
	if err != nil {
		return nil, err
	}
	wsURL, err := url.Parse(target.WebSocketDebuggerURL)
	if err != nil {
		return nil, fmt.Errorf("cdp websocket url: %w", err)
	}
	// Chromium advertises its container-internal port; route through the host relay.
	wsURL.Scheme = "ws"
	wsURL.Host = baseURL.Host

	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("cdp dial: %w", err)
	}
	defer conn.Close()

	payload := map[string]any{"id": 1, "method": method}
	if params != nil {
		payload["params"] = params
	}
	if err := conn.WriteJSON(payload); err != nil {
		return nil, fmt.Errorf("cdp write: %w", err)
	}
	for {
		_ = conn.SetReadDeadline(time.Now().Add(m.timeout))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("cdp response: %w", err)
		}
		var response struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &response) != nil || response.ID != 1 {
			continue
		}
		if response.Error != nil {
			return nil, fmt.Errorf("cdp %s: %s", method, response.Error.Message)
		}
		return response.Result, nil
	}
}

// Navigate sends the shared Chromium to an http(s) URL.
func (m *Manager) Navigate(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("only http/https URLs are allowed")
	}
	return m.call(ctx, "Page.navigate", map[string]string{"url": rawURL})
}

// Reload refreshes the shared page.
func (m *Manager) Reload(ctx context.Context) error {
	return m.call(ctx, "Page.reload", map[string]any{"ignoreCache": true})
}

// Back navigates the shared page back in its own history.
func (m *Manager) Back(ctx context.Context) error {
	return m.call(ctx, "Runtime.evaluate", map[string]string{"expression": "history.back()"})
}

// Forward navigates the shared page forward in its own history.
func (m *Manager) Forward(ctx context.Context) error {
	return m.call(ctx, "Runtime.evaluate", map[string]string{"expression": "history.forward()"})
}
