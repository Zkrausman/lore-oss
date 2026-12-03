package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validMessage = "VALID: request/result pair conforms to schema 1.0\n"

func fixture(name string) string {
	return filepath.Join("..", "fixtures", name)
}

func TestValidationCompatibility(t *testing.T) {
	cases := []struct {
		name, request, result, diagnostic string
		exit                              int
		prefix                            bool
	}{
		{"valid", "request.json", "result.json", "", 0, false},
		{"wrong version", "request.json", "wrong-version.json", "INVALID: result.schema_version: expected version '1.0'", 1, false},
		{"missing ID", "missing-id.json", "result.json", "INVALID: request: missing required field(s): request_id", 1, false},
		{"ID mismatch", "request.json", "id-mismatch.json", "INVALID: result.request_id: does not match request.request_id", 1, false},
		{"invalid status", "request.json", "invalid-status.json", "INVALID: result.status: expected one of: complete, incomplete, unavailable", 1, false},
		{"complete empty citations", "request.json", "missing-citations.json", "INVALID: result.citations: complete result requires at least one citation", 1, false},
		{"malformed JSON", "request.json", "malformed.json", "INVALID: result: cannot read JSON:", 1, true},
		{"improper type", "request.json", "wrong-type.json", "INVALID: result.citations: expected array", 1, false},
		{"incomplete empty citations", "request.json", "incomplete-empty.json", "", 0, false},
		{"unavailable empty citations", "request.json", "unavailable-empty.json", "", 0, false},
		{"complete multiple citations", "request.json", "complete-multiple.json", "", 0, false},
		{"invalid disposition", "request.json", "invalid-review.json", "INVALID: result.review.disposition: expected one of: accepted, held, pending, rejected", 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run([]string{"validate", fixture(tc.request), fixture(tc.result)}, &stdout, &stderr)
			if exit != tc.exit {
				t.Fatalf("exit=%d want=%d stdout=%q stderr=%q", exit, tc.exit, stdout.String(), stderr.String())
			}
			if tc.exit == 0 {
				if stdout.String() != validMessage || stderr.Len() != 0 {
					t.Fatalf("unexpected streams: stdout=%q stderr=%q", stdout.String(), stderr.String())
				}
				return
			}
			if stdout.Len() != 0 {
				t.Fatalf("invalid result wrote stdout=%q", stdout.String())
			}
			actual := strings.TrimSuffix(stderr.String(), "\n")
			if tc.prefix {
				if !strings.HasPrefix(actual, tc.diagnostic) {
					t.Fatalf("stderr=%q want prefix %q", actual, tc.diagnostic)
				}
			} else if actual != tc.diagnostic {
				t.Fatalf("stderr=%q want=%q", actual, tc.diagnostic)
			}
		})
	}
}

func nullable(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func checkOptional(t *testing.T, name string, actual, expected *string) {
	t.Helper()
	if actual == nil || expected == nil {
		if (actual == nil) != (expected == nil) {
			t.Fatalf("%s: null mismatch: actual=%v expected=%v", name, actual, expected)
		}
		return
	}
	if *actual != *expected {
		t.Fatalf("%s=%q want=%q", name, *actual, *expected)
	}
}

func fixtureDigest(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(fixture(name))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func TestReceiptCompatibility(t *testing.T) {
	const requestHash = "8f2ac2c8e081ab78efbb0e930309e3ed83dd5d6c031f7292931e7e3da80cb7b4"
	const resultHash = "d25b00515b4258d00a692e5172b5620692e71a370a261e24e5a266c4e10880a7"
	const changedHash = "8c301bf35fa6e73fd43a9b240ff2fbb5fb94146136a101b9705c9a402b0c8025"
	const malformedHash = "3c0a6cebb83aa748658b2f4a15134b49f149a7804e8186acd9fbcb3807abc873"
	const mismatchHash = "fe35b030d06800115568b1d7524101f690df9e4217003b8d4637b1019c822f29"
	cases := []struct {
		name, request, result, validation, diagnostic, id, disposition, requestHash, resultHash string
		exit                                                                                    int
	}{
		{"valid", "request.json", "result.json", "VALID", "", "fiction-001", "pending", requestHash, resultHash, 0},
		{"changed bytes", "request.json", "result-byte-change.json", "VALID", "", "fiction-001", "pending", requestHash, changedHash, 0},
		{"ID mismatch", "request.json", "id-mismatch.json", "INVALID", "result.request_id: does not match request.request_id", "fiction-001", "pending", requestHash, mismatchHash, 1},
		{"malformed result", "request.json", "malformed.json", "INVALID", "result: cannot read JSON:", "fiction-001", "", requestHash, malformedHash, 1},
		{"missing result", "request.json", "intentionally-absent-result.json", "INVALID", "result: cannot read input:", "", "", requestHash, "", 1},
		{"malformed request", "malformed.json", "result.json", "INVALID", "request: cannot read JSON:", "", "", malformedHash, resultHash, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if fixtureDigest(t, tc.request) != tc.requestHash {
				t.Fatal("request fixture bytes changed")
			}
			if tc.resultHash != "" {
				if fixtureDigest(t, tc.result) != tc.resultHash {
					t.Fatal("result fixture bytes changed")
				}
			} else if _, err := os.Lstat(fixture(tc.result)); !os.IsNotExist(err) {
				t.Fatalf("intentionally absent fixture is not confirmed absent: %v", err)
			}
			var stdout, stderr bytes.Buffer
			exit := run([]string{"receipt", fixture(tc.request), fixture(tc.result)}, &stdout, &stderr)
			if exit != tc.exit || stderr.Len() != 0 {
				t.Fatalf("exit=%d want=%d stderr=%q", exit, tc.exit, stderr.String())
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal(stdout.Bytes(), &keys); err != nil {
				t.Fatal(err)
			}
			expectedKeys := []string{"contract_version", "diagnostic", "receipt_version", "request_id", "request_sha256", "research_verified", "result_sha256", "structural_validation", "supplied_review_disposition_unverified"}
			if len(keys) != len(expectedKeys) {
				t.Fatalf("unexpected receipt key count=%d", len(keys))
			}
			for _, key := range expectedKeys {
				if _, ok := keys[key]; !ok {
					t.Fatalf("missing receipt key %q", key)
				}
			}
			var actual receiptRecord
			if err := json.Unmarshal(stdout.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if actual.ContractVersion != "1.0" || actual.ReceiptVersion != "1.0" || actual.ResearchVerified || actual.StructuralValidation != tc.validation {
				t.Fatalf("unexpected version/verification/status: %+v", actual)
			}
			checkOptional(t, "request_id", actual.RequestID, nullable(tc.id))
			checkOptional(t, "request_sha256", actual.RequestSHA256, nullable(tc.requestHash))
			checkOptional(t, "result_sha256", actual.ResultSHA256, nullable(tc.resultHash))
			checkOptional(t, "disposition", actual.SuppliedReviewDispositionUnverified, nullable(tc.disposition))
			if tc.diagnostic == "" {
				checkOptional(t, "diagnostic", actual.Diagnostic, nil)
			} else if actual.Diagnostic == nil || !strings.HasPrefix(*actual.Diagnostic, tc.diagnostic) {
				t.Fatalf("diagnostic=%v want prefix=%q", actual.Diagnostic, tc.diagnostic)
			}
		})
	}
}
