package pkg

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// isolateOpenSCADHostInstalls keeps the host's side-by-side nightly install
// from outranking the stand-ins a test puts on PATH.
func isolateOpenSCADHostInstalls(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		return
	}
	for _, key := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}
}

func TestFindOpenSCADPrefersNightly(t *testing.T) {
	isolateOpenSCADHostInstalls(t)
	nightlyDir := t.TempDir()
	stableDir := t.TempDir()
	nightlyPath := writeFakeOpenSCADNamed(t, nightlyDir, "openscad-nightly",
		"#!/bin/sh\necho 'OpenSCAD version 2025.05.16'\n",
		"@echo off\r\necho OpenSCAD version 2025.05.16\r\n")
	writeFakeOpenSCAD(t, stableDir,
		"#!/bin/sh\necho 'OpenSCAD version 2024.01'\n",
		"@echo off\r\necho OpenSCAD version 2024.01\r\n")
	t.Setenv("PATH", nightlyDir+string(os.PathListSeparator)+stableDir)

	info, err := findOpenSCAD()
	if err != nil {
		t.Fatalf("findOpenSCAD: %v", err)
	}
	if filepath.Clean(info.Path) != filepath.Clean(nightlyPath) {
		t.Fatalf("Path = %q; want nightly executable %q", info.Path, nightlyPath)
	}
	if !strings.Contains(info.Version, "2025.05.16") {
		t.Fatalf("Version = %q; want the nightly version", info.Version)
	}
}

func TestFindOpenSCADFallsBackToStableWhenNightlyFails(t *testing.T) {
	isolateOpenSCADHostInstalls(t)
	nightlyDir := t.TempDir()
	stableDir := t.TempDir()
	writeFakeOpenSCADNamed(t, nightlyDir, "openscad-nightly",
		"#!/bin/sh\nexit 1\n",
		"@echo off\r\nexit /b 1\r\n")
	stablePath := writeFakeOpenSCAD(t, stableDir,
		"#!/bin/sh\necho 'OpenSCAD version 2024.01'\n",
		"@echo off\r\necho OpenSCAD version 2024.01\r\n")
	t.Setenv("PATH", nightlyDir+string(os.PathListSeparator)+stableDir)

	info, err := findOpenSCAD()
	if err != nil {
		t.Fatalf("findOpenSCAD: %v", err)
	}
	if filepath.Clean(info.Path) != filepath.Clean(stablePath) {
		t.Fatalf("Path = %q; want the working stable executable %q", info.Path, stablePath)
	}
	if !strings.Contains(info.Version, "2024.01") {
		t.Fatalf("Version = %q; want the stable version", info.Version)
	}
}

func TestPlatformOpenSCADNightlyPathsFindsWindowsInstall(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("side-by-side nightly folders are a Windows install layout")
	}
	programFiles := t.TempDir()
	t.Setenv("ProgramFiles", programFiles)
	for _, key := range []string{"ProgramW6432", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}

	installDir := filepath.Join(programFiles, "OpenSCAD (Nightly)")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	consoleWrapper := filepath.Join(installDir, "openscad.com")
	if err := os.WriteFile(consoleWrapper, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := platformOpenSCADNightlyPaths()
	if len(got) == 0 {
		t.Fatal("expected the side-by-side nightly install to be discovered")
	}
	if filepath.Clean(got[0]) != filepath.Clean(consoleWrapper) {
		t.Fatalf("first candidate = %q; want console wrapper %q", got[0], consoleWrapper)
	}
}
