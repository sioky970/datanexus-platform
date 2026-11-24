package localapi

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datanexus/browser-agent/internal/browser"
	"datanexus/browser-agent/internal/config"
	"datanexus/browser-agent/internal/profiles"
)

// Server hosts the local web UI and local API.
type Server struct {
	cfg      config.Config
	version  string
	browsers *browser.Manager
	profiles *profiles.Store
}

// New builds a local API server.
func New(cfg config.Config, version string) (*Server, error) {
	store, err := profiles.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open cookie profiles: %w", err)
	}
	return &Server{
		cfg:      cfg,
		version:  version,
		browsers: browser.NewManager(),
		profiles: store,
	}, nil
}

// Close releases local storage resources.
func (s *Server) Close() error {
	return s.profiles.Close()
}

type deviceState struct {
	DeviceID     string `json:"deviceId"`
	Bound        bool   `json:"bound"`
	Owner        string `json:"owner,omitempty"`
	CloudBaseURL string `json:"cloudBaseUrl"`
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/local/device", s.handleDevice)
	mux.HandleFunc("/api/local/browser", s.handleBrowser)
	mux.HandleFunc("/api/local/browser/", s.handleBrowserAction)
	mux.HandleFunc("/api/local/profiles", s.handleProfiles)
	mux.HandleFunc("/api/local/profiles/", s.handleProfileItem)
	mux.HandleFunc("/api/local/vnc/", s.handleVNC)
	mux.Handle("/", s.staticHandler())
	return withLogging(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
		"time":    time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	state := deviceState{
		Bound:        false,
		CloudBaseURL: s.cfg.CloudBaseURL,
	}
	raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "device.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &state)
		state.CloudBaseURL = s.cfg.CloudBaseURL
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleBrowser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	status, err := s.browsers.Status(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleBrowserAction(w http.ResponseWriter, r *http.Request) {
	action := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/local/browser/"), "/")
	if action == "" {
		http.NotFound(w, r)
		return
	}

	switch action {
	case "state":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		state, err := s.browsers.PageState(r.Context())
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, state)
		return
	case "navigate":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
			return
		}
		if err := s.browsers.Navigate(r.Context(), body.URL); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	case "back", "forward", "reload":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var err error
		switch action {
		case "back":
			err = s.browsers.Back(r.Context())
		case "forward":
			err = s.browsers.Forward(r.Context())
		case "reload":
			err = s.browsers.Reload(r.Context())
		}
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.browsers.Action(r.Context(), action); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	status, err := s.browsers.Status(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// handleVNC proxies noVNC HTTP and WebSocket traffic under the local API path.
func (s *Server) handleVNC(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/local/vnc/")
	if rest == "" {
		http.Redirect(w, r, "/api/local/vnc/", http.StatusTemporaryRedirect)
		return
	}
	upstream, err := url.Parse(s.cfg.VNCURL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	const prefix = "/api/local/vnc"
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = upstream.Scheme
		req.URL.Host = upstream.Host
		req.URL.Path = strings.TrimPrefix(req.URL.Path, prefix)
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		req.Host = upstream.Host
		// noVNC/websockify does not need the management UI origin.
		req.Header.Del("Referer")
		req.Header.Del("Origin")
	}
	proxy.ServeHTTP(w, r)
}

func (s *Server) staticHandler() http.Handler {
	index := filepath.Join(s.cfg.WebDir, "index.html")
	if _, err := os.Stat(index); err == nil {
		fileServer := http.FileServer(http.Dir(s.cfg.WebDir))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html"):
				w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			case strings.HasPrefix(r.URL.Path, "/assets/"):
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("BrowserAgent local service is running. Configure web_dir to serve the management UI.\n"))
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
