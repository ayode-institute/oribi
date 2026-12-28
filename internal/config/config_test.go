// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadReadsOneToFourFilesystemPaths(t *testing.T) {
	for _, want := range [][]string{
		{"/", "/home", "/tmp"},
		{"/data"},
		{"/", "/boot", "/var", "/srv"},
	} {
		body := `{"version":1,"filesystems":["` + strings.Join(want, `","`) + `"]}`
		got, err := Load(writeConfig(t, body))
		if err != nil {
			t.Fatalf("Load(%v): %v", want, err)
		}
		if got.Version != Version || !reflect.DeepEqual(got.Filesystems, want) {
			t.Fatalf("Load(%v) = %+v", want, got)
		}
	}
}

func TestLoadWithoutFilesystemsUsesDefaults(t *testing.T) {
	path := writeConfig(t, `{"version":1,"assistant":{"enabled":true}}`)
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Filesystems, DefaultFilesystems()) {
		t.Fatalf("Filesystems = %v, want %v", got.Filesystems, DefaultFilesystems())
	}
}

func TestLoadRefusesUnusableConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"wrong version", `{"version":2,"filesystems":["/"]}`, "version"},
		{"missing version", `{"filesystems":["/"]}`, "version"},
		{"unknown field", `{"version":1,"paths":["/"]}`, "unknown"},
		{"trailing content", `{"version":1,"filesystems":["/"]}{}`, "trailing"},
		{"no paths", `{"version":1,"filesystems":[]}`, "between 1 and 4"},
		{"too many paths", `{"version":1,"filesystems":["/","/a","/b","/c","/d"]}`, "between 1 and 4"},
		{"empty path", `{"version":1,"filesystems":[""]}`, "non-empty"},
		{"relative path", `{"version":1,"filesystems":["home"]}`, "absolute"},
		{"unclean path", `{"version":1,"filesystems":["/home/"]}`, "absolute"},
		{"duplicate path", `{"version":1,"filesystems":["/","/"]}`, "duplicates"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveUsesDefaultsOnlyForAnAbsentDefaultFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Filesystems, DefaultFilesystems()) {
		t.Fatalf("default Resolve = %v, want %v", got.Filesystems, DefaultFilesystems())
	}

	path := filepath.Join(dir, "oribi", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"filesystems":["/data"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Filesystems, []string{"/data"}) {
		t.Fatalf("default Resolve = %v, want [/data]", got.Filesystems)
	}
}

func TestResolveRefusesAnExplicitMissingOrRelativeFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	if _, err := Resolve(missing); err == nil || !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("Resolve(%q) = %v, want a refusal naming the file", missing, err)
	}
	if _, err := Resolve("config.json"); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("Resolve(relative) = %v, want an absolute-path refusal", err)
	}
}
