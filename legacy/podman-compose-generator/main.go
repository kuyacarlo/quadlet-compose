package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

var version = "dev"

func main() {
	var (
		flagVersion  bool
		flagVerbose  bool
		flagDryrun   bool
		flagUser     bool
		flagNoKmsg   bool
	)

	flag.BoolVar(&flagVersion, "version", false, "Print version information and exit")
	flag.BoolVar(&flagVerbose, "v", false, "Print debug information")
	flag.BoolVar(&flagDryrun, "dryrun", false, "Run in dryrun mode printing debug information")
	flag.BoolVar(&flagUser, "user", false, "Run as systemd user")
	flag.BoolVar(&flagNoKmsg, "no-kmsg-log", false, "Don't log to kmsg")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nAs a systemd generator:\n")
		fmt.Fprintf(os.Stderr, "  %s <normal-dir> [early-dir] [late-dir]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "\nSource directories (scanned in order):\n")
		fmt.Fprintf(os.Stderr, "  ~/.config/containers/compose/\n")
		fmt.Fprintf(os.Stderr, "  /etc/containers/compose/users/\n")
		fmt.Fprintf(os.Stderr, "  $XDG_RUNTIME_DIR/containers/compose/\n")
	}

	flag.Parse()

	if flagVersion {
		fmt.Printf("podman-compose-generator version %s\n", version)
		return
	}

	composeDirs := resolveComposeDirs()

	if flagDryrun || flagVerbose {
		fmt.Fprintf(os.Stderr, "podman-compose-generator: source directories:\n")
		for _, d := range composeDirs {
			fmt.Fprintf(os.Stderr, "  %s\n", d)
		}
		fmt.Fprintf(os.Stderr, "podman-compose-generator: user mode: %v\n", flagUser)
		fmt.Fprintf(os.Stderr, "podman-compose-generator: no-kmsg-log: %v\n", flagNoKmsg)
	}

	// If no positional args, run in dryrun/inspect mode (print what would be generated).
	args := flag.Args()
	if len(args) == 0 {
		if !flagDryrun {
			flag.Usage()
			os.Exit(1)
		}
		if err := dryRun(composeDirs); err != nil {
			fmt.Fprintf(os.Stderr, "podman-compose-generator: %v\n", err)
			os.Exit(1)
		}
		return
	}

	normalDir := args[0]

	if flagDryrun || flagVerbose {
		fmt.Fprintf(os.Stderr, "podman-compose-generator: output dir: %s\n", normalDir)
	}

	if flagDryrun {
		if err := dryRun(composeDirs); err != nil {
			fmt.Fprintf(os.Stderr, "podman-compose-generator: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := run(composeDirs, normalDir); err != nil {
		if !flagNoKmsg {
			logKmsg(fmt.Sprintf("podman-compose-generator: %v", err))
		}
		fmt.Fprintf(os.Stderr, "podman-compose-generator: %v\n", err)
		os.Exit(1)
	}
}

// resolveComposeDirs returns all compose directories to scan, in order.
// If PODMAN_COMPOSE_GENERATOR_COMPOSE_DIR is set, only that directory is used.
func resolveComposeDirs() []string {
	if dir := os.Getenv("PODMAN_COMPOSE_GENERATOR_COMPOSE_DIR"); dir != "" {
		return []string{dir}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "podman-compose-generator: cannot determine home directory: %v\n", err)
		os.Exit(1)
	}

	dirs := []string{
		filepath.Join(home, ".config", "containers", "compose"),
		"/etc/containers/compose/users",
	}

	// XDG_RUNTIME_DIR (e.g. /run/user/1000)
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		dirs = append(dirs, filepath.Join(xdg, "containers", "compose"))
	}

	return dirs
}

// logKmsg writes a message to /dev/kmsg if available (for early-boot logging).
func logKmsg(msg string) {
	f, err := os.OpenFile("/dev/kmsg", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\n", msg)
}

// dryRun prints what units would be generated without writing anything.
func dryRun(composeDirs []string) error {
	files := scanAllDirs(composeDirs)

	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "podman-compose-generator: no compose files found\n")
		return nil
	}

	for _, f := range files {
		info, err := parseComposeFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "podman-compose-generator: skipping %s: %v\n", f, err)
			continue
		}

		unit := generateUnit(info)
		unitName := info.Name + ".service"

		fmt.Printf("--- %s ---\n", unitName)
		fmt.Print(unit)
		fmt.Println()
	}

	return nil
}

// run scans composeDirs for compose files and generates systemd units into normalDir.
func run(composeDirs []string, normalDir string) error {
	files := scanAllDirs(composeDirs)

	if len(files) == 0 {
		return nil
	}

	// Ensure the wants directory exists.
	wantsDir := filepath.Join(normalDir, "default.target.wants")
	if err := os.MkdirAll(wantsDir, 0755); err != nil {
		return fmt.Errorf("creating wants dir: %w", err)
	}

	seen := make(map[string]bool)
	for _, f := range files {
		info, err := parseComposeFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "podman-compose-generator: skipping %s: %v\n", f, err)
			continue
		}

		// First occurrence of a name wins (user config takes precedence).
		unitName := info.Name + ".service"
		if seen[unitName] {
			continue
		}
		seen[unitName] = true

		unit := generateUnit(info)
		unitPath := filepath.Join(normalDir, unitName)

		if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", unitPath, err)
		}

		// Create wants symlink: default.target.wants/<name>.service → ../<name>.service
		linkPath := filepath.Join(wantsDir, unitName)
		target := filepath.Join("..", unitName)
		os.Remove(linkPath)
		if err := os.Symlink(target, linkPath); err != nil {
			return fmt.Errorf("creating symlink %s: %w", linkPath, err)
		}
	}

	return nil
}

// scanAllDirs scans all compose directories and returns all compose files found.
// Directories are scanned in order; user dirs first for precedence.
func scanAllDirs(dirs []string) []string {
	var all []string
	for _, dir := range dirs {
		files, err := scanComposeFiles(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "podman-compose-generator: scanning %s: %v\n", dir, err)
			continue
		}
		all = append(all, files...)
	}
	return all
}

// scanComposeFiles returns all *.yml and *.yaml files in dir, recursively.
func scanComposeFiles(dir string) ([]string, error) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}

	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := filepath.Ext(d.Name())
		if ext == ".yml" || ext == ".yaml" {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}
