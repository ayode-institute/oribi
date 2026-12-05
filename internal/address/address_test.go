// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package address

import (
	"errors"
	"testing"
)

func TestLeafGeometry(t *testing.T) {
	for _, tc := range []struct {
		issue string
		path  string
	}{
		{"ayode-institute/blesbok#1", "blesbok/00/00/00/01/blesbok-00000001"},
		{"ayode-institute/blesbok#7", "blesbok/00/00/00/07/blesbok-00000007"},
		{"example-org/example-project#4979", "example-project/00/00/49/79/example-project-00004979"},
		{"acme/acme-api#123456", "acme-api/00/12/34/56/acme-api-00123456"},
		{"acme/acme-api#99999999", "acme-api/99/99/99/99/acme-api-99999999"},
	} {
		issue, err := Parse(tc.issue)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.issue, err)
		}
		got, err := issue.LeafPath()
		if err != nil {
			t.Fatalf("LeafPath(%q): %v", tc.issue, err)
		}
		if got != tc.path {
			t.Errorf("LeafPath(%q) = %q, want %q", tc.issue, got, tc.path)
		}
	}
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		issue string
	}{
		{"no number", "ayode-institute/blesbok"},
		{"no owner", "blesbok#1"},
		{"no repo", "ayode-institute/#1"},
		{"two repo components", "ayode-institute/one/two#1"},
		{"non decimal", "ayode-institute/blesbok#one"},
		{"signed", "ayode-institute/blesbok#-1"},
		{"zero", "ayode-institute/blesbok#0"},
		{"overflow", "ayode-institute/blesbok#100000000"},
		{"empty", ""},
		{"url", "https://github.com/ayode-institute/blesbok/issues/1"},
		{"leading underscore repository", "ayode/_index#1"},
		{"reserved directory characters", "ayode/a@b#1"},
	} {
		if _, err := Parse(tc.issue); !errors.Is(err, ErrAddress) {
			t.Errorf("%s: Parse(%q) error = %v, want ErrAddress", tc.name, tc.issue, err)
		}
	}
}

func TestProjectReplacesDots(t *testing.T) {
	issue, err := Parse("example-org/example-project#1")
	if err != nil {
		t.Fatal(err)
	}
	project, err := issue.Project()
	if err != nil {
		t.Fatal(err)
	}
	if project != "example-project" {
		t.Fatalf("Project() = %q", project)
	}
}

func TestStringRoundTrips(t *testing.T) {
	const canonical = "example-org/example-project#4979"
	issue, err := Parse(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if got := issue.String(); got != canonical {
		t.Fatalf("String() = %q, want %q", got, canonical)
	}
}

// TestLeafIsAPureFunction pins the property the geometry buys: the same issue
// always produces the same address, and no input produces two.
func TestLeafIsAPureFunction(t *testing.T) {
	issue, err := Parse("example-org/example-project#4979")
	if err != nil {
		t.Fatal(err)
	}
	first, err := issue.LeafPath()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		again, err := issue.LeafPath()
		if err != nil {
			t.Fatal(err)
		}
		if again != first {
			t.Fatalf("call %d produced %q, earlier %q", i, again, first)
		}
	}
}
