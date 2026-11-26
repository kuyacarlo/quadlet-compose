package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// ComposeInfo holds the parsed metadata from a compose file.
type ComposeInfo struct {
	Name             string
	SourcePath       string
	ExternalNetworks []string
	// Autostart is false when the compose file sets
	// x-quadlet-compose-disable: true. The unit is still generated so it can
	// be started manually, but no default.target.wants symlink is created.
	Autostart bool
	// StopMode is "down" (default) or "stop", set via
	// x-quadlet-compose-stop: stop|down.
	StopMode string
}

// composeFile is a minimal representation of a Docker Compose file.
type composeFile struct {
	Name     string                       `yaml:"name"`
	Networks map[string]composeNetworkDef `yaml:"networks"`

	XDisable bool   `yaml:"x-quadlet-compose-disable"`
	XStop    string `yaml:"x-quadlet-compose-stop"`
}

type composeNetworkDef struct {
	External bool `yaml:"external"`
}

var validUnitName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// sanitizeUnitName coerces name into a safe systemd unit basename.
// Returns "" if nothing usable remains.
func sanitizeUnitName(name string) string {
	name = strings.TrimSpace(name)
	if validUnitName.MatchString(name) {
		return name
	}
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// parseComposeFile reads a compose YAML and extracts name + external networks.
func parseComposeFile(path string) (*ComposeInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cf composeFile
	if err := yaml.Unmarshal(data, &cf); err != nil {
		return nil, err
	}

	name := cf.Name
	if name == "" {
		// Fallback: filename without extension.
		base := filepath.Base(path)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	name = sanitizeUnitName(name)
	if name == "" {
		return nil, fmt.Errorf("cannot derive a valid unit name")
	}

	var extNets []string
	for netName, netDef := range cf.Networks {
		if netDef.External {
			extNets = append(extNets, netName)
		}
	}

	stopMode := "down"
	switch strings.ToLower(strings.TrimSpace(cf.XStop)) {
	case "", "down":
	case "stop":
		stopMode = "stop"
	default:
		fmt.Fprintf(os.Stderr, "quadlet-compose-generator: %s: ignoring invalid x-quadlet-compose-stop %q (want stop|down)\n", path, cf.XStop)
	}

	return &ComposeInfo{
		Name:             name,
		SourcePath:       path,
		ExternalNetworks: extNets,
		Autostart:        !cf.XDisable,
		StopMode:         stopMode,
	}, nil
}
