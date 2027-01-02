package unit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ResolveSecretsHook returns the secrets hook executable. The hook protocol is
// <hook> <provider> <ref> <output-env-file>; quadlet-compose never talks to a
// secrets manager itself.
func ResolveSecretsHook(override string) string {
	if hook := strings.TrimSpace(override); hook != "" {
		return hook
	}
	if hook := strings.TrimSpace(os.Getenv("COMPOSE_SYSTEMD_SECRETS_HOOK")); hook != "" {
		return hook
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "compose-secrets")
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath("compose-secrets"); err == nil {
		return p
	}
	return "compose-secrets"
}

// ResolveSecretsDir returns the runtime directory holding fetched env files.
func ResolveSecretsDir(override string) string {
	if dir := strings.TrimSpace(override); dir != "" {
		return dir
	}
	if dir := strings.TrimSpace(os.Getenv("COMPOSE_SYSTEMD_SECRETS_DIR")); dir != "" {
		return dir
	}
	if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" {
		return filepath.Join(runtimeDir, "compose-secrets")
	}
	return filepath.Join("/run/user", strconv.Itoa(os.Getuid()), "compose-secrets")
}
