package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
)

func TestGenCommand_SimpleFile(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGen(t, composePath)
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "# Managed by hitch")
	assertContains(t, out, "Description=hitch: myapp")
	assertContains(t, out, "ExecStart=/usr/bin/podman compose -f simple.yml up -d")
	assertContains(t, out, "WantedBy=default.target")
}

func TestGenCommand_WithNetworks(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "with-networks.yml")

	out, err := executeGen(t, composePath)
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "Description=hitch: mystack")
	assertContains(t, out, "ExecStartPre=/bin/sh -c '/usr/bin/podman network exists backend || /usr/bin/podman network create backend'")
	assertContains(t, out, "ExecStartPre=/bin/sh -c '/usr/bin/podman network exists frontend || /usr/bin/podman network create frontend'")
}

func TestBuildOptsPrintsComposeWarningsToStderr(t *testing.T) {
	composePath := filepath.Join(t.TempDir(), "compose.yml")
	content := "version: \"3.9\"\nservices:\n  app:\n    image: example/app\n"
	if err := os.WriteFile(composePath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := &cobra.Command{}
	addGenFlags(cmd)
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	if _, err := buildOpts(cmd, composePath); err != nil {
		t.Fatalf("buildOpts() error = %v", err)
	}

	for _, want := range []string{
		"top-level version is obsolete",
		`service "app" does not define a restart policy`,
		`service "app" does not define depends_on`,
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr %q does not contain warning %q", stderr.String(), want)
		}
	}
}

func TestGenCommand_WithNameFlag(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGenWithArgs(t, composePath, "--name", "custom-name")
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "Description=hitch: custom-name")
}

func TestGenCommand_WithAfterFlag(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGenWithArgs(t, composePath, "--after", "pihole.service")
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "pihole.service")
}

func TestGenCommand_WithEnvFileFlag(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGenWithArgs(t, composePath, "--env-file", "/srv/app/.env")
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "EnvironmentFile=/srv/app/.env")
}

func TestGenCommand_WithTimeoutFlag(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGenWithArgs(t, composePath, "--timeout", "300")
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}

	assertContains(t, out, "TimeoutStartSec=300")
}

func TestGenCommand_MissingFile(t *testing.T) {
	_, err := executeGen(t, "/nonexistent/path/compose.yml")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestGenCommand_NoArgs(t *testing.T) {
	_, errNoArgs := captureStdout(func() error {
		rootCmd.SetArgs([]string{"gen"})
		return rootCmd.Execute()
	})
	if errNoArgs == nil {
		t.Fatal("expected error for no args, got nil")
	}
}

// --- helpers ---

// stdoutMu serializes stdout capture since os.Stdout is global.
var stdoutMu sync.Mutex

func resolveTestdata(t *testing.T) string {
	t.Helper()
	// cmd/ is one level below root, testdata is at root
	td, err := filepath.Abs("../testdata")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(td); err != nil {
		t.Fatalf("testdata not found at %s: %v", td, err)
	}
	return td
}

func executeGen(t *testing.T, composePath string) (string, error) {
	t.Helper()
	return executeGenWithArgs(t, composePath)
}

func executeGenWithArgs(t *testing.T, composePath string, extraArgs ...string) (string, error) {
	t.Helper()
	args := []string{"gen", composePath}
	args = append(args, extraArgs...)

	var execErr error
	out, _ := captureStdout(func() error {
		rootCmd.SetArgs(args)
		execErr = rootCmd.Execute()
		return execErr
	})
	return out, execErr
}

func captureStdout(f func() error) (string, error) {
	stdoutMu.Lock()
	defer stdoutMu.Unlock()

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	os.Stdout = w

	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		io.Copy(&buf, r)
		close(done)
	}()

	execErr := f()

	w.Close()
	<-done
	os.Stdout = origStdout

	return buf.String(), execErr
}

func assertContains(t *testing.T, output, substr string) {
	t.Helper()
	if !strings.Contains(output, substr) {
		t.Errorf("output missing %q\n\nGot:\n%s", substr, output)
	}
}

func TestGenCommand_WithSecretsFlag(t *testing.T) {
	testdata := resolveTestdata(t)
	composePath := filepath.Join(testdata, "simple.yml")

	out, err := executeGenWithArgs(t, composePath,
		"--name", "myapp",
		"--secrets", "openbao:custom/ref",
		"--secrets-hook", "/usr/local/bin/compose-secrets",
		"--secrets-dir", "/run/user/1000/compose-secrets",
	)
	if err != nil {
		t.Fatalf("gen command failed: %v", err)
	}
	assertContains(t, out, "ExecStartPre=/usr/local/bin/compose-secrets openbao custom/ref /run/user/1000/compose-secrets/myapp.env")
	assertContains(t, out, "EnvironmentFile=-/run/user/1000/compose-secrets/myapp.env")
}
