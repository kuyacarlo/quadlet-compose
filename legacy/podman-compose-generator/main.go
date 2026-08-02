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
		flagVersion bool
		flagVerbose bool
		flagDryrun  bool
		flagUser    bool
	)

	flag.BoolVar(&flagVersion, "version", false, "Print version information and exit")
	flag.BoolVar(&flagVerbose, "v", false, "Print debug information")
	flag.BoolVar(&flagDryrun, "dryrun", false, "Run in dryrun mode printing debug information")
	flag.BoolVar(&flagUser, "user", false, "Run as systemd user")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nAs a systemd generator:\n")
		fmt.Fprintf(os.Stderr, "  %s <normal-dir> [early-dir] [late-dir]\n", os.Args[0])
	}

	flag.Parse()

	if flagVersion {
		fmt.Printf("complet-generator version %s\n", version)
		return
	}

	composeDir := resolveComposeDir()

	if flagDryrun || flagVerbose {
		fmt.Fprintf(os.Stderr, "complet-generator: compose dir: %s\n", composeDir)
		fmt.Fprintf(os.Stderr, "complet-generator: user mode: %v\n", flagUser)
	}

	// If no positional args, run in dryrun/inspect mode (print what would be generated).
	args := flag.Args()
	if len(args) == 0 {
		if !flagDryrun {
			flag.Usage()
			os.Exit(1)
		}
		if err := dryRun(composeDir); err != nil {
			fmt.Fprintf(os.Stderr, "complet-generator: %v\n", err)
			os.Exit(1)
		}
		return
	}

	normalDir := args[0]

	if flagDryrun || flagVerbose {
		fmt.Fprintf(os.Stderr, "complet-generator: output dir: %s\n", normalDir)
	}

	if flagDryrun {
		if err := dryRun(composeDir); err != nil {
			fmt.Fprintf(os.Stderr, "complet-generator: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := run(composeDir, normalDir); err != nil {
		fmt.Fprintf(os.Stderr, "complet-generator: %v\n", err)
		os.Exit(1)
	}
}

// resolveComposeDir determines the compose directory to scan.
func resolveComposeDir() string {
	if dir := os.Getenv("COMPLET_COMPOSE_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "complet-generator: cannot determine home directory: %v\n", err)
		os.Exit(1)
	}
	return filepath.Join(home, ".config", "containers", "compose")
}

// dryRun prints what units would be generated without writing anything.
func dryRun(composeDir string) error {
	files, err := scanComposeFiles(composeDir)
	if err != nil {
		return fmt.Errorf("scanning %s: %w", composeDir, err)
	}

	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "complet-generator: no compose files found in %s\n", composeDir)
		return nil
	}

	for _, f := range files {
		info, err := parseComposeFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "complet-generator: skipping %s: %v\n", f, err)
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

// run scans composeDir for compose files and generates systemd units into normalDir.
func run(composeDir, normalDir string) error {
	files, err := scanComposeFiles(composeDir)
	if err != nil {
		return fmt.Errorf("scanning %s: %w", composeDir, err)
	}

	if len(files) == 0 {
		return nil
	}

	// Ensure the wants directory exists.
	wantsDir := filepath.Join(normalDir, "default.target.wants")
	if err := os.MkdirAll(wantsDir, 0755); err != nil {
		return fmt.Errorf("creating wants dir: %w", err)
	}

	for _, f := range files {
		info, err := parseComposeFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "complet-generator: skipping %s: %v\n", f, err)
			continue
		}

		unit := generateUnit(info)
		unitName := info.Name + ".service"
		unitPath := filepath.Join(normalDir, unitName)

		if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", unitPath, err)
		}

		// Create wants symlink: default.target.wants/<name>.service → ../<name>.service
		linkPath := filepath.Join(wantsDir, unitName)
		target := filepath.Join("..", unitName)
		// Remove any existing symlink (ignore error if not present).
		os.Remove(linkPath)
		if err := os.Symlink(target, linkPath); err != nil {
			return fmt.Errorf("creating symlink %s: %w", linkPath, err)
		}
	}

	return nil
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
