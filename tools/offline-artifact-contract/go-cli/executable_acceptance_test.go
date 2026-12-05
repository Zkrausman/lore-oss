package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Exercise the documented examples against the compiled main executable,
// rather than invoking the command dispatcher in the test process.
func TestExecutableSummaryAndReceiptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "lore-artifact")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	build.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("offline CLI build: %v\n%s", err, output)
	}
	inputs := make(map[string][]byte)
	for _, name := range []string{"request.json", "result.json", "result-byte-change.json"} {
		data, err := os.ReadFile(fixture(name))
		if err != nil {
			t.Fatal(err)
		}
		inputs[name] = data
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	invoke := func(args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("run compiled CLI: %v", err)
			}
			return exit.ExitCode(), stdout.String(), stderr.String()
		}
		return 0, stdout.String(), stderr.String()
	}

	const summary = "VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: complete\nSupplied citations: 1\nSupplied review disposition (unverified): pending\n"
	if code, stdout, stderr := invoke("summary", "request.json", "result.json"); code != 0 || stdout != summary || stderr != "" {
		t.Fatalf("summary exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	const distinctSummary = "VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: complete\nSupplied citation rows: 1\nDistinct supplied reference strings: 1\nSupplied review disposition (unverified): pending\n"
	if code, stdout, stderr := invoke("summary", "request.json", "result.json", "--distinct-references"); code != 0 || stdout != distinctSummary || stderr != "" {
		t.Fatalf("distinct-reference summary exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	const jsonSummary = `{"contract_version":"1.0","distinct_supplied_reference_strings":1,"request_id":"fiction-001","research_verified":false,"structural_validation":"VALID","summary_version":"1.0","supplied_citation_rows":1,"supplied_result_status":"complete","supplied_review_disposition_unverified":"pending"}` + "\n"
	if code, stdout, stderr := invoke("summary", "request.json", "result.json", "--json"); code != 0 || stdout != jsonSummary || stderr != "" {
		t.Fatalf("JSON summary exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	code, receipt, stderr := invoke("receipt", "request.json", "result.json")
	if code != 0 || stderr != "" {
		t.Fatalf("receipt exit=%d stdout=%q stderr=%q", code, receipt, stderr)
	}
	// Assert the exact documented receipt facts and byte identities, with no
	// inference of authenticity or acceptance.
	var fields map[string]any
	if err := json.Unmarshal([]byte(receipt), &fields); err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"contract_version": "1.0", "diagnostic": nil, "receipt_version": "1.0",
		"request_id": "fiction-001", "request_sha256": fmt.Sprintf("%x", sha256.Sum256(inputs["request.json"])),
		"research_verified": false, "result_sha256": fmt.Sprintf("%x", sha256.Sum256(inputs["result.json"])),
		"structural_validation": "VALID", "supplied_review_disposition_unverified": "pending",
	}
	expectedBytes, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	if receipt != string(expectedBytes)+"\n" || len(fields) != len(expected) {
		t.Fatalf("unexpected exact receipt: %q", receipt)
	}
	if err := os.WriteFile(filepath.Join(dir, "saved-receipt.json"), []byte(receipt), 0600); err != nil {
		t.Fatal(err)
	}

	const match = "MATCH: structural receipt matches local inputs; research not verified\n"
	if code, stdout, stderr := invoke("verify-receipt", "saved-receipt.json", "request.json", "result.json"); code != 0 || stdout != match || stderr != "" {
		t.Fatalf("verify exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	const mismatch = "INVALID: receipt: receipt does not match local inputs: differing fields: \"result_sha256\"\n"
	if code, stdout, stderr := invoke("verify-receipt", "saved-receipt.json", "request.json", "result-byte-change.json"); code != 1 || stdout != "" || stderr != mismatch {
		t.Fatalf("changed bytes exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	const pairJSON = `{"check_kind":"request_result_pair","contract_version":"1.0","request_result_pair_checked":true,"research_verified":false,"structural_validation":"VALID"}` + "\n"
	if code, stdout, stderr := invoke("validate", "request.json", "result.json", "--json"); code != 0 || stdout != pairJSON || stderr != "" {
		t.Fatalf("pair JSON exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	const matchJSON = `{"check_kind":"local_receipt_comparison","contract_version":"1.0","local_receipt_match":true,"request_result_pair_checked":true,"research_verified":false,"structural_validation":"VALID"}` + "\n"
	if code, stdout, stderr := invoke("verify-receipt", "saved-receipt.json", "request.json", "result.json", "--json"); code != 0 || stdout != matchJSON || stderr != "" {
		t.Fatalf("match JSON exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if err := os.WriteFile(filepath.Join(dir, "malformed-receipt.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"validate", "request.json", "absent.json"},
		{"verify-receipt", "saved-receipt.json", "request.json", "result-byte-change.json"},
		{"verify-receipt", "malformed-receipt.json", "request.json", "result.json"},
		{"verify-receipt", "saved-receipt.json", "absent.json", "result.json"},
	} {
		before, beforeStdout, beforeStderr := invoke(args...)
		code, stdout, stderr := invoke(append(args, "--json")...)
		if before != 1 || beforeStdout != "" || code != 1 || stdout != "" || stderr != beforeStderr {
			t.Fatalf("invalid %v: exit=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}

	for name, before := range inputs {
		after, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("fixture %s altered: %v", name, err)
		}
	}
}
