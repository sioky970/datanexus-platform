package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ContainerName is the single Chromium shared by the user and the agent.
const ContainerName = "ba-browser"

// Status is the shared browser state exposed to the management UI.
type Status struct {
	Container string `json:"container"`
	State     string `json:"state"`
	Health    string `json:"health"`
	VNCURL    string `json:"vncUrl"`
	CDPURL    string `json:"cdpUrl"`
}

// Manager controls the shared browser container through the Docker CLI.
type Manager struct {
	timeout time.Duration
}

// NewManager returns a manager with a bounded Docker command timeout.
func NewManager() *Manager {
	return &Manager{timeout: 20 * time.Second}
}

// Status reports container state and the loopback URLs the UI consumes.
func (m *Manager) Status(ctx context.Context) (Status, error) {
	status := Status{
		Container: ContainerName,
		State:     "not-found",
		Health:    "none",
		VNCURL:    "http://127.0.0.1:6080/",
		CDPURL:    "http://127.0.0.1:9222/json/version",
	}
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "inspect", "-f",
		"{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}", ContainerName,
	).CombinedOutput()
	if err != nil {
		// A missing container is a valid "not-found" state, not a service error.
		return status, nil
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 2)
	status.State = parts[0]
	if len(parts) > 1 {
		status.Health = parts[1]
	}
	return status, nil
}

// Action starts, stops, or restarts the shared browser container.
func (m *Manager) Action(ctx context.Context, action string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("unsupported browser action %q", action)
	}
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", action, ContainerName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %s %s: %w: %s", action, ContainerName, err, strings.TrimSpace(string(out)))
	}
	return nil
}
