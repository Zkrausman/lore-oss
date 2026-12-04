package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratedReceiptRoundTrip(t *testing.T) {
	var receipt, stderr bytes.Buffer
	request, result := fixture("request.json"), fixture("result.json")
	if code := run([]string{"receipt", request, result}, &receipt, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("receipt exit=%d stderr=%q", code, stderr.String())
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(receipt.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if value, ok := fields["research_verified"]; !ok || string(value) != "false" {
		t.Fatalf("research_verified=%s", value)
	}
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(path, receipt.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if code := run([]string{"verify-receipt", path, request, result}, &stdout, &stderr); code != 0 || stderr.Len() != 0 || stdout.String() != "MATCH: structural receipt matches local inputs; research not verified\n" {
		t.Fatalf("verify exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}
