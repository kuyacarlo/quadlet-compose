package unit

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateWithSecrets(t *testing.T) {
	opts := Opts{
		Name:            "vaulted",
		ComposePath:     "/srv/vaulted/compose.yml",
		ComposeFilename: "compose.yml",
		WorkingDir:      "/srv/vaulted",
		ComposeBin:      "/usr/bin/podman compose",
		GeneratedAt:     time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
		SecretProvider:  "openbao",
		SecretRef:       "vaulted",
		SecretsHook:     "/usr/local/bin/compose-secrets",
		SecretsDir:      "/run/user/1000/compose-secrets",
	}
	got := Generate(opts)
	envPath := "/run/user/1000/compose-secrets/vaulted.env"
	for _, want := range []string{
		"ExecStartPre=/usr/local/bin/compose-secrets openbao vaulted " + envPath,
		"EnvironmentFile=-" + envPath,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Index(got, "ExecStartPre=/usr/local/bin/compose-secrets") > strings.Index(got, "ExecStart=/usr/bin/podman compose") {
		t.Errorf("secrets hook appears after ExecStart:\n%s", got)
	}
}

func TestGenerateWithoutSecretsOmitsHook(t *testing.T) {
	opts := Opts{
		Name:            "plain",
		ComposePath:     "/srv/plain/compose.yml",
		ComposeFilename: "compose.yml",
		WorkingDir:      "/srv/plain",
		ComposeBin:      "/usr/bin/podman compose",
		GeneratedAt:     time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
	}
	got := Generate(opts)
	if strings.Contains(got, "compose-secrets") || strings.Contains(got, "EnvironmentFile=") {
		t.Errorf("unexpected secrets lines:\n%s", got)
	}
}

func TestGenerateWithPublicProviderRef(t *testing.T) {
	opts := Opts{
		Name:            "app",
		ComposePath:     "/srv/app/compose.yml",
		ComposeFilename: "compose.yml",
		WorkingDir:      "/srv/app",
		ComposeBin:      "/usr/bin/podman compose",
		GeneratedAt:     time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
		SecretProvider:  "infisical",
		SecretRef:       "prod/app",
		SecretsHook:     "/opt/hooks/secrets",
		SecretsDir:      "/tmp/secrets-runtime",
	}
	got := Generate(opts)
	if !strings.Contains(got, "ExecStartPre=/opt/hooks/secrets infisical prod/app /tmp/secrets-runtime/app.env") {
		t.Errorf("missing provider/ref hook line:\n%s", got)
	}
}
