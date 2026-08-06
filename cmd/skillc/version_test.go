package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommandPrintsVersion(t *testing.T) {
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command failed: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got == "" {
		t.Fatal("version command printed nothing")
	}
}

func TestResolveVersionPrefersStampedValue(t *testing.T) {
	t.Cleanup(func() { version = "" })
	version = "v1.2.3"

	if got := resolveVersion(); got != "v1.2.3" {
		t.Fatalf("resolveVersion() = %q, want %q", got, "v1.2.3")
	}
}

func TestResolveVersionFallsBackWhenUnstamped(t *testing.T) {
	t.Cleanup(func() { version = "" })
	version = ""

	if got := resolveVersion(); got == "" {
		t.Fatal("resolveVersion() returned an empty string")
	}
}
