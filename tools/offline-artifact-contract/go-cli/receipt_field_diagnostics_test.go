package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The neutral saved receipt contains only scalar values; marshal each field
// separately so key iteration order is a controlled test variable.
func fixtureReceiptOrder(t *testing.T, fields map[string]any, reverse bool) string {
	t.Helper()
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if reverse {
		for i, j := 0, len(keys)-1; i < j; i, j = i+1, j-1 {
			keys[i], keys[j] = keys[j], keys[i]
		}
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		k, err := json.Marshal(key)
		if err != nil {
			t.Fatal(err)
		}
		v, err := json.Marshal(fields[key])
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, string(k)+":"+string(v))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestReceiptFieldDiagnostics(t *testing.T) {
	fresh := func() map[string]any {
		t.Helper()
		var fields map[string]any
		if err := json.Unmarshal([]byte(savedValidReceipt), &fields); err != nil {
			t.Fatal(err)
		}
		return fields
	}
	single := fresh()
	single["request_id"] = "fiction-other"
	missing := fresh()
	delete(missing, "diagnostic")
	extra := fresh()
	extra["extra_note"] = "fictional value never printed"
	mixed := fresh()
	delete(mixed, "diagnostic")
	delete(mixed, "receipt_version")
	mixed["extra_z"] = "fictional extra value"
	mixed["extra_a"] = []string{"fictional nested value"}
	mixed["research_verified"] = true
	mixed["request_id"] = "fiction-other"
	mixed["result_sha256"] = "fictional hash value"
	const prefix = "INVALID: receipt: receipt does not match local inputs: "
	const mixedDiagnostic = prefix + "missing fields: \"diagnostic\", \"receipt_version\"; extra fields: \"extra_a\", \"extra_z\"; differing fields: \"request_id\", \"research_verified\", \"result_sha256\"\n"
	cases := []struct {
		name, data, diagnostic string
		exit                   int
	}{
		{"single difference", fixtureReceiptOrder(t, single, false), prefix + "differing fields: \"request_id\"\n", 1},
		{"missing field", fixtureReceiptOrder(t, missing, false), prefix + "missing fields: \"diagnostic\"\n", 1},
		{"extra field", fixtureReceiptOrder(t, extra, false), prefix + "extra fields: \"extra_note\"\n", 1},
		{"mixed categories", fixtureReceiptOrder(t, mixed, false), mixedDiagnostic, 1},
		{"mixed reversed keys", fixtureReceiptOrder(t, mixed, true), mixedDiagnostic, 1},
		{"matching reversed keys", fixtureReceiptOrder(t, fresh(), true), "", 0},
		{"non-object", "[]", prefix + "expected object\n", 1},
	}
	req, res := fixture("request.json"), fixture("result.json")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "receipt.json")
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			before := []string{*checkedFileDigest(t, path), *checkedFileDigest(t, req), *checkedFileDigest(t, res)}
			var stdout, stderr bytes.Buffer
			exit := run([]string{"verify-receipt", path, req, res}, &stdout, &stderr)
			expectedOut := ""
			if tc.exit == 0 {
				expectedOut = "MATCH: structural receipt matches local inputs; research not verified\n"
			}
			if exit != tc.exit || stdout.String() != expectedOut || stderr.String() != tc.diagnostic {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want %d %q %q", exit, stdout.String(), stderr.String(), tc.exit, expectedOut, tc.diagnostic)
			}
			for i, p := range []string{path, req, res} {
				if *checkedFileDigest(t, p) != before[i] {
					t.Fatalf("input %d changed", i)
				}
			}
		})
	}
}
