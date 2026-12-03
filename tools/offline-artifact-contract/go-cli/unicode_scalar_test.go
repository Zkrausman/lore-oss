package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func scalarFixture(name string) string {
	return filepath.Join("testdata", name)
}

func checkedFileDigest(t *testing.T, path string) *string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	return &digest
}

func TestUnicodeScalarArtifacts(t *testing.T) {
	cases := []struct {
		name, request, result, errorLocation, id, disposition string
		checkRequestOnly                                      bool
	}{
		{"isolated high in request", scalarFixture("surrogate-request-high.json"), fixture("result.json"), "request", "", "", true},
		{"isolated high in result", fixture("request.json"), scalarFixture("surrogate-result-high.json"), "result", "fiction-001", "", false},
		{"isolated low in result", fixture("request.json"), scalarFixture("surrogate-result-low.json"), "result", "fiction-001", "", false},
		{"high followed by nonlow escape", fixture("request.json"), scalarFixture("surrogate-result-high-nonlow.json"), "result", "fiction-001", "", false},
		{"literal backslash and valid pair", scalarFixture("surrogate-request-literal-escape.json"), scalarFixture("surrogate-result-valid-pair.json"), "", "fiction-001", "pending", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diagnostic := ""
			exit := 0
			if tc.errorLocation != "" {
				diagnostic = tc.errorLocation + ": cannot read JSON: unpaired Unicode surrogate escape"
				exit = 1
			}
			var stdout, stderr bytes.Buffer
			checkValidator := func(args []string, success string) {
				t.Helper()
				stdout.Reset()
				stderr.Reset()
				actual := run(args, &stdout, &stderr)
				if actual != exit {
					t.Fatalf("exit=%d want=%d stdout=%q stderr=%q", actual, exit, stdout.String(), stderr.String())
				}
				if exit == 0 {
					if stdout.String() != success || stderr.Len() != 0 {
						t.Fatalf("unexpected success streams: %q %q", stdout.String(), stderr.String())
					}
				} else if stdout.Len() != 0 || stderr.String() != "INVALID: "+diagnostic+"\n" {
					t.Fatalf("unexpected error streams: %q %q", stdout.String(), stderr.String())
				}
			}
			if tc.checkRequestOnly {
				checkValidator([]string{"validate-request", tc.request}, requestOnlySuccess)
			}
			checkValidator([]string{"validate", tc.request, tc.result}, validMessage)
			stdout.Reset()
			stderr.Reset()
			actual := run([]string{"receipt", tc.request, tc.result}, &stdout, &stderr)
			if actual != exit || stderr.Len() != 0 {
				t.Fatalf("receipt exit=%d want=%d stderr=%q", actual, exit, stderr.String())
			}
			var record receiptRecord
			if err := json.Unmarshal(stdout.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			status := "VALID"
			if exit != 0 {
				status = "INVALID"
			}
			if record.StructuralValidation != status || record.ResearchVerified {
				t.Fatalf("unexpected receipt status/verification: %+v", record)
			}
			checkOptional(t, "request ID", record.RequestID, nullable(tc.id))
			checkOptional(t, "request hash", record.RequestSHA256, checkedFileDigest(t, tc.request))
			checkOptional(t, "result hash", record.ResultSHA256, checkedFileDigest(t, tc.result))
			checkOptional(t, "diagnostic", record.Diagnostic, nullable(diagnostic))
			checkOptional(t, "supplied disposition", record.SuppliedReviewDispositionUnverified, nullable(tc.disposition))
		})
	}
}
