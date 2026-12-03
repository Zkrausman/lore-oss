package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMalformedJSONDiagnosticContext(t *testing.T) {
	syntax := filepath.Join("testdata", "malformed-syntax.json")
	cases := []struct {
		name, request, result, role, input string
		truncated, requestOnly             bool
	}{
		{"truncated request", fixture("malformed.json"), fixture("result.json"), "request", fixture("malformed.json"), true, true},
		{"truncated result", fixture("request.json"), fixture("malformed.json"), "result", fixture("malformed.json"), true, false},
		{"syntax request", syntax, fixture("result.json"), "request", syntax, false, true},
		{"syntax result", fixture("request.json"), syntax, "result", syntax, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			check := func(diagnostic string) {
				t.Helper()
				prefix := tc.role + ": cannot read JSON: malformed JSON at or after byte offset "
				if tc.truncated {
					prefix = tc.role + ": cannot read JSON: unexpected end of JSON at byte offset "
				}
				if !strings.HasPrefix(diagnostic, prefix) {
					t.Fatalf("diagnostic=%q want prefix=%q", diagnostic, prefix)
				}
				offset, err := strconv.Atoi(strings.TrimPrefix(diagnostic, prefix))
				if err != nil || offset < 0 || offset > len(data) || (tc.truncated && offset != len(data)) {
					t.Fatalf("diagnostic has invalid byte offset: %q", diagnostic)
				}
			}
			var stdout, stderr bytes.Buffer
			validator := func(args []string) {
				t.Helper()
				stdout.Reset()
				stderr.Reset()
				exit := run(args, &stdout, &stderr)
				if exit != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "INVALID: ") {
					t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
				}
				check(strings.TrimSuffix(strings.TrimPrefix(stderr.String(), "INVALID: "), "\n"))
			}
			if tc.requestOnly {
				validator([]string{"validate-request", tc.request})
			}
			validator([]string{"validate", tc.request, tc.result})
			stdout.Reset()
			stderr.Reset()
			if exit := run([]string{"receipt", tc.request, tc.result}, &stdout, &stderr); exit != 1 || stderr.Len() != 0 {
				t.Fatalf("receipt exit=%d stderr=%q", exit, stderr.String())
			}
			var record receiptRecord
			if err := json.Unmarshal(stdout.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.Diagnostic == nil || record.StructuralValidation != "INVALID" || record.ResearchVerified {
				t.Fatalf("unexpected receipt: %+v", record)
			}
			check(*record.Diagnostic)
			checkOptional(t, "request hash", record.RequestSHA256, checkedFileDigest(t, tc.request))
			checkOptional(t, "result hash", record.ResultSHA256, checkedFileDigest(t, tc.result))
			id := ""
			if tc.role == "result" {
				id = "fiction-001"
			}
			checkOptional(t, "request ID", record.RequestID, nullable(id))
			checkOptional(t, "disposition", record.SuppliedReviewDispositionUnverified, nil)
		})
	}
}
