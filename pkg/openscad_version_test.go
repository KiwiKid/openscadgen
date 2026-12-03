package pkg

import (
	"strings"
	"testing"
)

func TestOpenSCADVersionIsOutOfDate(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    bool
	}{
		{name: "2021 release", version: "OpenSCAD version 2021.01", want: true},
		{name: "2023 release", version: "OpenSCAD version 2023.05.28", want: true},
		{name: "2024 release", version: "OpenSCAD version 2024.01", want: false},
		{name: "2025 release", version: "OpenSCAD version 2025.01.09", want: false},
		{name: "nightly suffix", version: "OpenSCAD version 2024.11.05.ai1234", want: false},
		{name: "unrecognised", version: "OpenSCAD test", want: false},
		{name: "empty", version: "", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := openSCADVersionIsOutOfDate(test.version); got != test.want {
				t.Fatalf("openSCADVersionIsOutOfDate(%q) = %t; want %t", test.version, got, test.want)
			}
		})
	}
}

func TestOpenSCADVersionLabel(t *testing.T) {
	tests := []struct {
		version string
		want    string
	}{
		{version: "OpenSCAD version 2021.01", want: "2021.01"},
		{version: "openscad version 2024.01.02", want: "2024.01.02"},
		{version: "OpenSCAD 2025.01.09", want: "2025.01.09"},
		{version: "2021.01", want: "2021.01"},
	}
	for _, test := range tests {
		if got := OpenSCADVersionLabel(test.version); got != test.want {
			t.Fatalf("OpenSCADVersionLabel(%q) = %q; want %q", test.version, got, test.want)
		}
	}
}

func TestProbeOpenSCADFlagsOldVersion(t *testing.T) {
	isolateOpenSCADHostInstalls(t)
	tmpDir := t.TempDir()
	writeFakeOpenSCAD(t, tmpDir,
		"#!/bin/sh\necho 'OpenSCAD version 2021.01'\n",
		"@echo off\r\necho OpenSCAD version 2021.01\r\n")
	t.Setenv("PATH", tmpDir)

	info, err := ProbeOpenSCAD()
	if err != nil {
		t.Fatalf("ProbeOpenSCAD: %v", err)
	}
	if !strings.Contains(info.Version, "2021.01") {
		t.Fatalf("Version = %q; want it to contain 2021.01", info.Version)
	}
	if !info.IsOutOfDate {
		t.Fatal("expected an old OpenSCAD version to be flagged out of date")
	}
}
