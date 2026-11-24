package localapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"datanexus/browser-agent/internal/browser"
	"datanexus/browser-agent/internal/profiles"
)

type profileRequest struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.profiles.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		active, err := s.profiles.ActiveID()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"profiles": list, "activeId": active})

	case http.MethodPost:
		var body profileRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" || len([]rune(name)) > 60 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "店铺名称不能为空且不超过 60 个字符"})
			return
		}
		platform := strings.ToLower(strings.TrimSpace(body.Platform))
		if platform == "" {
			platform = "jd"
		}
		raw, count, err := s.captureCookies(r.Context(), platform)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		if count == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "当前浏览器没有可保存的登录 Cookie，请先在共享浏览器中登录店铺",
			})
			return
		}
		profile, err := s.profiles.Save(name, platform, raw, count)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := s.profiles.SetActive(profile.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := s.profiles.MarkUsed(profile.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, profile)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleProfileItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/local/profiles/"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	if rest == "clear" {
		s.handleClearCookies(w, r)
		return
	}

	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid profile id"})
		return
	}
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case action == "" && r.Method == http.MethodDelete:
		if err := s.profiles.Delete(id); err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case action == "switch" && r.Method == http.MethodPost:
		s.handleSwitchProfile(w, r, id)

	case action == "capture" && r.Method == http.MethodPost:
		s.handleCaptureProfile(w, r, id)

	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleSwitchProfile(w http.ResponseWriter, r *http.Request, id int64) {
	profile, err := s.profiles.Get(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	raw, platform, err := s.profiles.Cookies(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var cookies []browser.Cookie
	if err := json.Unmarshal(raw, &cookies); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "decode stored cookies: " + err.Error()})
		return
	}
	if err := s.browsers.ReplaceCookies(r.Context(), cookies); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if err := s.profiles.SetActive(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := s.profiles.MarkUsed(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.openPlatformHome(r.Context(), platform)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profile": profile})
}

func (s *Server) handleCaptureProfile(w http.ResponseWriter, r *http.Request, id int64) {
	profile, err := s.profiles.Get(id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	raw, count, err := s.captureCookies(r.Context(), profile.Platform)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if count == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "当前浏览器没有该店铺平台的登录 Cookie，请先登录后再更新",
		})
		return
	}
	updated, err := s.profiles.UpdateCookies(id, raw, count)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if err := s.profiles.SetActive(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleClearCookies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.browsers.ReplaceCookies(r.Context(), nil); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if err := s.profiles.SetActive(0); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.openPlatformHome(r.Context(), "jd")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) captureCookies(ctx context.Context, platform string) ([]byte, int, error) {
	cookies, err := s.browsers.Cookies(ctx)
	if err != nil {
		return nil, 0, err
	}
	filtered := filterCookies(cookies, platform)
	raw, err := json.Marshal(filtered)
	if err != nil {
		return nil, 0, err
	}
	return raw, len(filtered), nil
}

// openPlatformHome makes the account switch visible. A failed navigation must
// not fail the switch itself, because cookies are already in place.
func (s *Server) openPlatformHome(ctx context.Context, platform string) {
	var home string
	switch platform {
	case "jd":
		home = "https://www.jd.com/"
	}
	if home != "" {
		_ = s.browsers.Navigate(ctx, home)
		return
	}
	_ = s.browsers.Reload(ctx)
}

func filterCookies(cookies []browser.Cookie, platform string) []browser.Cookie {
	if platform != "jd" {
		return cookies
	}
	filtered := make([]browser.Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		domain := strings.ToLower(strings.TrimPrefix(cookie.Domain, "."))
		switch {
		case domain == "jd.com", strings.HasSuffix(domain, ".jd.com"),
			domain == "jd.hk", strings.HasSuffix(domain, ".jd.hk"),
			domain == "3.cn", strings.HasSuffix(domain, ".3.cn"):
			filtered = append(filtered, cookie)
		}
	}
	return filtered
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, profiles.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}
