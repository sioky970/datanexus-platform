package browser

import (
	"context"
	"encoding/json"
	"fmt"
)

// Cookie is the subset of a CDP cookie we persist and restore. Values are
// sensitive; callers only receive them for switching a store profile.
type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires,omitempty"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite,omitempty"`
}

// Cookies returns every cookie in the shared Chromium profile.
func (m *Manager) Cookies(ctx context.Context) ([]Cookie, error) {
	raw, err := m.callResult(ctx, "Storage.getCookies", nil)
	if err != nil {
		raw, err = m.callResult(ctx, "Network.getAllCookies", nil)
	}
	if err != nil {
		return nil, err
	}
	var payload struct {
		Cookies []Cookie `json:"cookies"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decode cookies: %w", err)
	}
	for i := range payload.Cookies {
		if payload.Cookies[i].Expires < 0 {
			payload.Cookies[i].Expires = 0
		}
	}
	return payload.Cookies, nil
}

// ReplaceCookies clears the browser jar and restores a stored snapshot.
func (m *Manager) ReplaceCookies(ctx context.Context, cookies []Cookie) error {
	if err := m.clearCookies(ctx); err != nil {
		return err
	}
	clean := make([]Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie.Name == "" || cookie.Domain == "" {
			continue
		}
		if cookie.Expires < 0 {
			cookie.Expires = 0
		}
		if cookie.Path == "" {
			cookie.Path = "/"
		}
		clean = append(clean, cookie)
	}
	if len(clean) == 0 {
		return nil
	}
	if err := m.setCookies(ctx, clean); err != nil {
		return err
	}
	return nil
}

func (m *Manager) clearCookies(ctx context.Context) error {
	if err := m.call(ctx, "Storage.clearCookies", nil); err != nil {
		return m.call(ctx, "Network.clearBrowserCookies", nil)
	}
	return nil
}

func (m *Manager) setCookies(ctx context.Context, cookies []Cookie) error {
	params := map[string]any{"cookies": cookies}
	if err := m.call(ctx, "Storage.setCookies", params); err != nil {
		return m.call(ctx, "Network.setCookies", params)
	}
	return nil
}
