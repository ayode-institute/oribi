// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package registry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayode-institute/oribi/internal/address"
)

func TestRootIsARequiredLaunchParameter(t *testing.T) {
	if _, err := Open(""); !errors.Is(err, ErrRoot) {
		t.Fatalf("Open(\"\") error = %v, want ErrRoot", err)
	}
	if _, err := Open("relative/path"); !errors.Is(err, ErrRoot) {
		t.Fatalf("Open(relative) error = %v, want ErrRoot (a relative root diverges silently)", err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "absent")); !errors.Is(err, ErrRoot) {
		t.Fatalf("Open(absent) error = %v, want ErrRoot", err)
	}
}

func TestRefusesALegacyTreeByName(t *testing.T) {
	root := t.TempDir()
	// The retired shape: <host>/<date>/<instance>/registry-v2/…
	legacy := filepath.Join(root, "a-host", "20261128", "090608s227672Z-2638625-agent")
	if err := os.MkdirAll(filepath.Join(legacy, "registry-v2", "s00000000000000000001"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Open(root)
	if !errors.Is(err, ErrLegacy) {
		t.Fatalf("Open(legacy) error = %v, want ErrLegacy", err)
	}
}

func TestRefusesANonRegistry(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "some", "tree"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); !errors.Is(err, ErrRoot) {
		t.Fatalf("Open(non-registry) error = %v, want ErrRoot", err)
	}
}

func TestAcceptsARegistryRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Path() != root {
		t.Fatalf("Path() = %q, want %q", opened.Path(), root)
	}
}

func TestLeafFollowsOnePointer(t *testing.T) {
	root := t.TempDir()
	umbrella := filepath.Join(root, "proj", "00", "00", "00", "07", "proj-00000007")
	covered := filepath.Join(root, "proj", "00", "00", "00", "01", "proj-00000001")
	for _, dir := range []string{umbrella, covered} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(umbrella, "@liveness"), `{"v":1,"verdict":"working"}`)
	write(t, filepath.Join(covered, "@pointer"), `{"v":1,"issue":"o/p#1","umbrella":"o/p#7","leaf":"proj/00/00/00/07/proj-00000007"}`)

	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse("o/proj#1")
	if err != nil {
		t.Fatal(err)
	}
	leaf, found, err := opened.Leaf(issue)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected the pointer to resolve")
	}
	if leaf.Rel != "proj/00/00/00/07/proj-00000007" {
		t.Fatalf("leaf = %q", leaf.Rel)
	}
	if leaf.Via == nil || leaf.Via.Umbrella != "o/p#7" {
		t.Fatalf("the pointer that redirected the lookup must be reported: %+v", leaf.Via)
	}
}

func TestPointerChainIsADefect(t *testing.T) {
	root := t.TempDir()
	head := filepath.Join(root, "proj", "00", "00", "00", "09", "proj-00000009")
	mid := filepath.Join(root, "proj", "00", "00", "00", "10", "proj-00000010")
	for _, dir := range []string{head, mid} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(head, "@pointer"), `{"v":1,"leaf":"proj/00/00/00/10/proj-00000010"}`)
	write(t, filepath.Join(mid, "@pointer"), `{"v":1,"leaf":"proj/00/00/00/11/proj-00000011"}`)

	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := address.Parse("o/proj#9")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := opened.Leaf(issue); !errors.Is(err, ErrPointerChain) {
		t.Fatalf("error = %v, want ErrPointerChain (one hop only)", err)
	}
}

func TestReferenceEscapeIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"../outside", "/absolute/path", "..", "a/../../b"} {
		if _, err := opened.resolve(ref); !errors.Is(err, ErrEscape) {
			t.Errorf("resolve(%q) error = %v, want ErrEscape", ref, err)
		}
	}
}

func TestDanglingLiveLinkIsReportedNotOmitted(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_live"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../proj/00/00/00/99/proj-00000099", filepath.Join(root, "_live", "proj-00000099")); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	links, err := opened.LiveLinks()
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 {
		t.Fatalf("got %d links, want 1", len(links))
	}
	if links[0].Err == nil {
		t.Fatal("a dangling link must carry its reason")
	}
	if links[0].Target != "../proj/00/00/00/99/proj-00000099" {
		t.Fatalf("target = %q, want the relative target as stored", links[0].Target)
	}
}

func write(t *testing.T, path, line string) {
	t.Helper()
	body := line + "\n" + `{"_metadata":{"fileVersion":"` + zeros() + `"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func zeros() string {
	const hex = "0000000000000000000000000000000000000000000000000000000000000000"
	return hex
}
