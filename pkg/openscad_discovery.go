package pkg

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// openSCADExecutableCandidates returns the OpenSCAD executables OpenSCADGen
// will try, in preference order. Nightly builds come first because they support
// the newer language and renderer features that generated designs target, and
// a machine can have a stable and a nightly build installed side by side.
func openSCADExecutableCandidates() []string {
	var candidates []string
	add := func(paths ...string) {
		for _, path := range paths {
			if strings.TrimSpace(path) != "" {
				candidates = append(candidates, path)
			}
		}
	}

	// Some distributions package the nightly as openscad-nightly on PATH.
	if path, err := exec.LookPath("openscad-nightly"); err == nil {
		add(path)
	}
	// Windows installs nightlies in their own folder, outside PATH.
	add(platformOpenSCADNightlyPaths()...)
	// Fall back to the stable executable on PATH.
	if path, err := exec.LookPath("openscad"); err == nil {
		add(path)
	}
	return dedupeOpenSCADPaths(candidates)
}

// platformOpenSCADNightlyPaths lists existing side-by-side nightly installs
// that do not put openscad on PATH. Only Windows needs this: the macOS nightly
// cask replaces OpenSCAD.app and links openscad on PATH, and Linux nightlies
// are normally reachable as openscad-nightly.
func platformOpenSCADNightlyPaths() []string {
	if runtime.GOOS != "windows" {
		return nil
	}

	var dirs []string
	for _, base := range []string{
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramW6432"),
		os.Getenv("ProgramFiles(x86)"),
	} {
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		dirs = append(dirs,
			filepath.Join(base, "OpenSCAD (Nightly)"),
			filepath.Join(base, "OpenSCAD Nightly"),
		)
	}
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		dirs = append(dirs,
			filepath.Join(local, "Programs", "OpenSCAD (Nightly)"),
			filepath.Join(local, "Programs", "OpenSCAD Nightly"),
		)
	}

	var paths []string
	for _, dir := range dirs {
		for _, name := range []string{"openscad.com", "openscad.exe"} {
			path := filepath.Join(dir, name)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

// dedupeOpenSCADPaths keeps the first occurrence of each path, comparing
// case-insensitively on Windows where path casing is not significant.
func dedupeOpenSCADPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	unique := make([]string, 0, len(paths))
	for _, path := range paths {
		key := path
		if runtime.GOOS == "windows" {
			key = strings.ToLower(path)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, path)
	}
	return unique
}

// probeOpenSCADExecutable runs the executable to confirm it works and returns
// its version. A candidate that cannot run is skipped so a broken nightly never
// stops OpenSCADGen from falling back to a working stable install.
func probeOpenSCADExecutable(path string) (OpenSCADVersion, error) {
	output, err := exec.Command(path, "--version").CombinedOutput()
	if err != nil {
		return OpenSCADVersion{}, fmt.Errorf("%s --version: %w", path, err)
	}
	version := strings.TrimSpace(string(output))
	return OpenSCADVersion{
		Version:     version,
		Path:        path,
		IsOutOfDate: openSCADVersionIsOutOfDate(version),
	}, nil
}
