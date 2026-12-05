package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const resultOnlySuccess = "VALID: structural result only; conforms to schema 1.0; request ID not matched; research not verified\n"

func TestValidateResultControls(t *testing.T) {
	const help = "usage: lore-artifact validate-result RESULT.json [--json]\n\nCheck one local result against schema 1.0. No request is required.\nDoes not check whether the request ID matches a request.\nAppend --json for a minimal structural-only, unpaired success record.\n\nStructural validation does not verify research or establish acceptance.\n"
	for _, tc := range []struct {
		args     []string
		exit     int
		out, err string
	}{
		{[]string{"validate-result"}, 2, "", expectedUsage},
		{[]string{"validate-result", fixture("result.json"), "extra"}, 2, "", expectedUsage},
		{[]string{"validate-result", "--help"}, 0, help, ""},
		{[]string{"validate-result", "-h"}, 0, help, ""},
	} {
		var stdout, stderr bytes.Buffer
		code := run(tc.args, &stdout, &stderr)
		if code != tc.exit || stdout.String() != tc.out || stderr.String() != tc.err {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", tc.args, code, stdout.String(), stderr.String())
		}
	}
	writer := &failingOutput{}
	var stderr bytes.Buffer
	if code := run([]string{"validate-result", fixture("result.json")}, writer, &stderr); code != 1 || writer.writes != 1 || stderr.String() != "cannot write result validation result: injected output failure\n" {
		t.Fatalf("write failure exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
}

func TestExecutableValidateResult(t *testing.T) {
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
	// No request files are present for the result-only cases.
	files := []string{"result.json", "complete-multiple.json", "incomplete-empty.json", "unavailable-empty.json", "id-mismatch.json", "wrong-version.json", "wrong-type.json", "invalid-status.json", "missing-citations.json", "invalid-review.json", "malformed.json"}
	for _, name := range files {
		data, err := os.ReadFile(fixture(name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(fixture("result.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad-id.json"), bytes.Replace(data, []byte(`"fiction-001"`), []byte(`"-fiction"`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "empty.json"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file       string
		exit       int
		diagnostic string
		prefix     bool
	}{
		{"result.json", 0, "", false},
		{"complete-multiple.json", 0, "", false},
		{"incomplete-empty.json", 0, "", false},
		{"unavailable-empty.json", 0, "", false},
		{"id-mismatch.json", 0, "", false},
		{"wrong-version.json", 1, "INVALID: result.schema_version: expected version '1.0'\n", false},
		{"wrong-type.json", 1, "INVALID: result.citations: expected array\n", false},
		{"invalid-status.json", 1, "INVALID: result.status: expected one of: complete, incomplete, unavailable\n", false},
		{"missing-citations.json", 1, "INVALID: result.citations: complete result requires at least one citation\n", false},
		{"invalid-review.json", 1, "INVALID: result.review.disposition: expected one of: accepted, held, pending, rejected\n", false},
		{"malformed.json", 1, "INVALID: result: cannot read JSON:", true},
		{"bad-id.json", 1, "INVALID: result.request_id: expected 1–64 ASCII letters, digits, dots, underscores or hyphens, starting with a letter or digit\n", false},
		{"empty.json", 1, "INVALID: result: cannot read JSON: unexpected end of JSON at byte offset 0\n", false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			code, stdout, stderr := invoke("validate-result", tc.file)
			want := ""
			if tc.exit == 0 {
				want = resultOnlySuccess
			}
			if code != tc.exit || stdout != want || (!tc.prefix && stderr != tc.diagnostic) || (tc.prefix && !strings.HasPrefix(stderr, tc.diagnostic)) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}

	request, err := os.ReadFile(fixture("request.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "request.json"), request, 0600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := invoke("validate", "request.json", "id-mismatch.json"); code != 1 || stdout != "" || stderr != "INVALID: result.request_id: does not match request.request_id\n" {
		t.Fatalf("pair still requires ID match: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// The old pair precedence checks the mismatch before a later status error.
	different, err := os.ReadFile(fixture("id-mismatch.json"))
	if err != nil {
		t.Fatal(err)
	}
	compound := bytes.Replace(different, []byte(`"complete"`), []byte(`"unknown"`), 1)
	if err := os.WriteFile(filepath.Join(dir, "compound.json"), compound, 0600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := invoke("validate", "request.json", "compound.json"); code != 1 || stdout != "" || stderr != "INVALID: result.request_id: does not match request.request_id\n" {
		t.Fatalf("pair precedence changed: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, stdout, stderr := invoke("validate-result", "compound.json"); code != 1 || stdout != "" || stderr != "INVALID: result.status: expected one of: complete, incomplete, unavailable\n" {
		t.Fatalf("result-only checks remaining fields: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
