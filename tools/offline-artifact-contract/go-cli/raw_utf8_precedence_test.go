package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Produce only a fixed fictional byte substitution, without changing the
// permissions or original fixtures. The resulting document has one raw
// non-UTF-8 byte inside an otherwise ordinary JSON string.
func invalidUTF8Fixture(t *testing.T, original, name string) string {
	t.Helper()
	data, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	needle := []byte("Pebblemere")
	if bytes.Count(data, needle) == 0 {
		t.Fatal("fictional marker missing")
	}
	data = bytes.Replace(data, needle, []byte{'P', 0xff, 'e', 'b', 'b', 'l', 'e', 'm', 'e', 'r', 'e'}, 1)
	path := filepath.Join(t.TempDir(), name)
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type firstErrorCase struct {
	name, request, result, validatePrefix, receiptPrefix, requestID, disposition string
	requestRead, resultRead, requestOnly                                         bool
}

func assertFirstError(t *testing.T, tc firstErrorCase) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	checkValidator := func(args []string, prefix string) {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		exit := run(args, &stdout, &stderr)
		if exit != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "INVALID: "+prefix) {
			t.Fatalf("validator exit=%d stdout=%q stderr=%q want prefix=%q", exit, stdout.String(), stderr.String(), prefix)
		}
	}
	if tc.requestOnly {
		checkValidator([]string{"validate-request", tc.request}, tc.validatePrefix)
	}
	checkValidator([]string{"validate", tc.request, tc.result}, tc.validatePrefix)
	stdout.Reset()
	stderr.Reset()
	exit := run([]string{"receipt", tc.request, tc.result}, &stdout, &stderr)
	if exit != 1 || stderr.Len() != 0 {
		t.Fatalf("receipt exit=%d stderr=%q", exit, stderr.String())
	}
	var record receiptRecord
	if err := json.Unmarshal(stdout.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record.StructuralValidation != "INVALID" || record.ResearchVerified || record.Diagnostic == nil || !strings.HasPrefix(*record.Diagnostic, tc.receiptPrefix) {
		t.Fatalf("unexpected receipt: %+v", record)
	}
	var requestHash, resultHash *string
	if tc.requestRead {
		requestHash = checkedFileDigest(t, tc.request)
	}
	if tc.resultRead {
		resultHash = checkedFileDigest(t, tc.result)
	}
	checkOptional(t, "request hash", record.RequestSHA256, requestHash)
	checkOptional(t, "result hash", record.ResultSHA256, resultHash)
	checkOptional(t, "request ID", record.RequestID, nullable(tc.requestID))
	checkOptional(t, "disposition", record.SuppliedReviewDispositionUnverified, nullable(tc.disposition))
}

func TestRawInvalidUTF8(t *testing.T) {
	badRequest := invalidUTF8Fixture(t, fixture("request.json"), "request.json")
	badResult := invalidUTF8Fixture(t, fixture("result.json"), "result.json")
	cases := []firstErrorCase{
		{
			name: "invalid raw UTF-8 request", request: badRequest, result: fixture("result.json"),
			validatePrefix: "request: cannot read JSON: invalid UTF-8", receiptPrefix: "request: cannot read JSON: invalid UTF-8",
			requestRead: true, resultRead: true, requestOnly: true,
		},
		{
			name: "invalid raw UTF-8 result", request: fixture("request.json"), result: badResult,
			validatePrefix: "result: cannot read JSON: invalid UTF-8", receiptPrefix: "result: cannot read JSON: invalid UTF-8",
			requestID: "fiction-001", requestRead: true, resultRead: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertFirstError(t, tc) })
	}
}

func TestCompoundInputFirstError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-created.json")
	cases := []firstErrorCase{
		{
			name: "both paths missing", request: missing, result: missing,
			validatePrefix: "request: cannot read JSON:", receiptPrefix: "request: cannot read input:",
		},
		{
			name: "malformed request and missing result", request: fixture("malformed.json"), result: missing,
			validatePrefix: "request: cannot read JSON:", receiptPrefix: "result: cannot read input:",
			requestRead: true,
		},
		{
			name: "schema-invalid request and malformed result", request: fixture("missing-id.json"), result: fixture("malformed.json"),
			validatePrefix: "result: cannot read JSON:", receiptPrefix: "result: cannot read JSON:",
			requestRead: true, resultRead: true,
		},
		{
			name: "both documents have schema errors", request: filepath.Join("testdata", "request-wrong-version.json"), result: fixture("missing-citations.json"),
			validatePrefix: "request.schema_version: expected version '1.0'", receiptPrefix: "request.schema_version: expected version '1.0'",
			requestID: "fiction-request-only-001", disposition: "pending", requestRead: true, resultRead: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertFirstError(t, tc) })
	}
}
