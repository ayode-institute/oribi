// © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
// SPDX-License-Identifier: MIT
//
// Licensed under the MIT License. See LICENSE in the repository root.
// https://ayode.institute

package roles

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agents.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A purpose is taken as recorded. A role without one is absent, and an entry
// whose description is only whitespace is treated the same way: the caller
// shows no purpose rather than a blank it would have to explain.
func TestReadTakesEachRolesPurpose(t *testing.T) {
	path := writeConfig(t, `{
		"providers": {},
		"agents": {
			"a": {"description": "does a", "selection": "price", "choices": []},
			"b": {"selection": "price", "choices": []},
			"c": {"description": "   ", "selection": "price", "choices": []}
		}
	}`)
	purposes, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if purposes["a"] != "does a" {
		t.Fatalf("purpose a = %q", purposes["a"])
	}
	for _, name := range []string{"b", "c"} {
		if _, ok := purposes[name]; ok {
			t.Fatalf("role %q carries a purpose it did not record", name)
		}
	}
}

// The reader consumes an agents configuration, not any JSON file. A document
// with no agents node is refused by name rather than read as an empty set.
func TestReadRefusesAFileThatIsNotAnAgentsConfiguration(t *testing.T) {
	cases := map[string]string{
		"no agents":    `{"providers": {}}`,
		"malformed":    `{"agents": `,
		"empty agents": `{"agents": {}}`,
		"a JSON array": `[]`,
	}
	for name, body := range cases {
		if _, err := Read(writeConfig(t, body)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}
