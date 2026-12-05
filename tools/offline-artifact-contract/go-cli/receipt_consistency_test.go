package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const savedValidReceipt = `{"contract_version":"1.0","diagnostic":null,"receipt_version":"1.0","request_id":"fiction-001","request_sha256":"8f2ac2c8e081ab78efbb0e930309e3ed83dd5d6c031f7292931e7e3da80cb7b4","research_verified":false,"result_sha256":"d25b00515b4258d00a692e5172b5620692e71a370a261e24e5a266c4e10880a7","structural_validation":"VALID","supplied_review_disposition_unverified":"pending"}`

func TestVerifyReceipt(t *testing.T) {
	cases := []struct {
		name, data, request, result, diagnostic string
		code                                    int
	}{
		{"exact receipt", savedValidReceipt, fixture("request.json"), fixture("result.json"), "", 0},
		{"JSON whitespace", " \n" + savedValidReceipt + "\n ", fixture("request.json"), fixture("result.json"), "", 0},
		{"mismatched request hash", strings.Replace(savedValidReceipt, "8f2ac2c8", "0f2ac2c8", 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"mismatched result hash", strings.Replace(savedValidReceipt, "d25b0051", "025b0051", 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"different disposition", strings.Replace(savedValidReceipt, `"pending"`, `"held"`, 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"different version", strings.Replace(savedValidReceipt, `"receipt_version":"1.0"`, `"receipt_version":"2.0"`, 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"missing field", strings.Replace(savedValidReceipt, `"diagnostic":null,`, "", 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"extra field", strings.Replace(savedValidReceipt, "{", `{"extra":null,`, 1), fixture("request.json"), fixture("result.json"), "receipt does not match", 1},
		{"malformed receipt", "{", fixture("request.json"), fixture("result.json"), "receipt: cannot read JSON", 1},
		{"invalid pair", savedValidReceipt, fixture("missing-id.json"), fixture("result.json"), "request: missing required field", 1},
		{"missing receipt", "", fixture("request.json"), fixture("result.json"), "receipt: cannot read JSON", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "receipt.json")
			if tc.name != "missing receipt" {
				if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out, stderr bytes.Buffer
			code := run([]string{"verify-receipt", path, tc.request, tc.result}, &out, &stderr)
			if code != tc.code {
				t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), stderr.String())
			}
			if code == 0 {
				if out.String() != "MATCH: structural receipt matches local inputs; research not verified\n" || stderr.Len() != 0 {
					t.Fatalf("stdout %q stderr %q", out.String(), stderr.String())
				}
			} else if out.Len() != 0 || !strings.Contains(stderr.String(), tc.diagnostic) {
				t.Fatalf("stdout %q stderr %q", out.String(), stderr.String())
			}
			if tc.name != "missing receipt" {
				got, err := os.ReadFile(path)
				if err != nil || string(got) != tc.data {
					t.Fatalf("receipt changed: %v", err)
				}
			}
		})
	}
}
func TestVerifyReceiptChangedInputBytes(t *testing.T) {
	dir := t.TempDir()
	req := filepath.Join(dir, "request.json")
	res := filepath.Join(dir, "result.json")
	receipt := filepath.Join(dir, "receipt.json")
	for _, pair := range [][2]string{{fixture("request.json"), req}, {fixture("result.json"), res}} {
		data, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		if pair[1] == req {
			data = append(data, '\n')
		}
		if err = os.WriteFile(pair[1], data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(receipt, []byte(savedValidReceipt), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"verify-receipt", receipt, req, res}, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "receipt does not match") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), stderr.String())
	}
}
func TestVerifyReceiptUsageAndWriteError(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"verify-receipt"}, &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), stderr.String())
	}
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(path, []byte(savedValidReceipt), 0600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	failing := &failingOutput{}
	if code := run([]string{"verify-receipt", path, fixture("request.json"), fixture("result.json")}, failing, &stderr); code != 1 || !strings.Contains(stderr.String(), "cannot write receipt verification") || failing.writes != 1 {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
}

func TestPairCheckJSONControls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(path, []byte(savedValidReceipt), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args       []string
		diagnostic string
	}{
		{[]string{"validate", fixture("request.json"), fixture("result.json"), "--json"}, "cannot write validation result: injected output failure\n"},
		{[]string{"verify-receipt", path, fixture("request.json"), fixture("result.json"), "--json"}, "cannot write receipt verification: injected output failure\n"},
	} {
		writer := &failingOutput{}
		var stderr bytes.Buffer
		if code := run(tc.args, writer, &stderr); code != 1 || writer.writes != 1 || stderr.String() != tc.diagnostic {
			t.Fatalf("write failure exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
		}
		for _, extra := range [][]string{{"--json"}, {"extra"}} {
			var stdout, stderr bytes.Buffer
			args := append(append([]string{}, tc.args...), extra...)
			if code := run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.String() != expectedUsage {
				t.Fatalf("arity exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		}
	}
}
