package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const expectedSchemaReference = `usage: lore-artifact schema

Schema 1.0 — local artifact reference

Both documents must be single UTF-8 JSON objects. Required fields are
exact; unknown or duplicate object keys and invalid Unicode are rejected.
Schema version must be the string "1.0". Both request_id values must match
and contain 1–64 ASCII letters, digits, dots, underscores or hyphens,
starting with a letter or digit. Text fields marked nonblank cannot be
empty or whitespace-only.

Request object:
  schema_version  string "1.0"
  request_id      string (ID rule above)
  prompt          nonblank string

Result object:
  schema_version  string "1.0"
  request_id      string matching the request
  status          "complete", "incomplete", or "unavailable"
  summary         nonblank string
  citations       array of objects with exactly:
                    title       nonblank string
                    reference   nonblank string
                  complete requires at least one citation;
                  incomplete and unavailable allow an empty array.
                  Repeated supplied references are allowed.
  review          object with exactly:
                    disposition  "accepted", "held", "pending", or "rejected"
                    note         nonblank string

All fields are supplied by the artifact author. Structural validation does
not verify citations, research claims or establish acceptance.
`

func TestSchemaReferenceCommand(t *testing.T) {
	for _, args := range [][]string{{"schema"}, {"schema", "--help"}, {"schema", "-h"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 || stdout.String() != expectedSchemaReference || stderr.Len() != 0 {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"schema", "unexpected"}, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.String() != expectedUsage {
		t.Fatalf("usage exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stderr.Reset()
	writer := &failingOutput{}
	if code := run([]string{"schema"}, writer, &stderr); code != 1 || writer.writes != 1 || stderr.String() != "cannot write help: injected output failure\n" {
		t.Fatalf("output failure exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
}

func TestExecutableSchemaReferenceAndValidation(t *testing.T) {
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
	// Before copying any inputs, the schema reference must work with only
	// the executable present.
	for _, args := range [][]string{{"schema"}, {"schema", "--help"}, {"schema", "-h"}} {
		if code, stdout, stderr := invoke(args...); code != 0 || stdout != expectedSchemaReference || stderr != "" {
			t.Fatalf("schema exit=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	}
	files := []string{"request.json", "result.json", "wrong-version.json", "wrong-type.json", "missing-id.json", "invalid-status.json", "missing-citations.json", "invalid-review.json", "incomplete-empty.json", "unavailable-empty.json"}
	for _, name := range files {
		data, err := os.ReadFile(fixture(name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name           string
		args           []string
		exit           int
		stdout, stderr string
	}{
		{"valid request", []string{"validate-request", "request.json"}, 0, requestOnlySuccess, ""},
		{"missing ID", []string{"validate-request", "missing-id.json"}, 1, "", "INVALID: request: missing required field(s): request_id\n"},
		{"valid complete", []string{"validate", "request.json", "result.json"}, 0, validMessage, ""},
		{"valid incomplete empty", []string{"validate", "request.json", "incomplete-empty.json"}, 0, validMessage, ""},
		{"valid unavailable empty", []string{"validate", "request.json", "unavailable-empty.json"}, 0, validMessage, ""},
		{"wrong version", []string{"validate", "request.json", "wrong-version.json"}, 1, "", "INVALID: result.schema_version: expected version '1.0'\n"},
		{"citation type", []string{"validate", "request.json", "wrong-type.json"}, 1, "", "INVALID: result.citations: expected array\n"},
		{"invalid status", []string{"validate", "request.json", "invalid-status.json"}, 1, "", "INVALID: result.status: expected one of: complete, incomplete, unavailable\n"},
		{"required citation", []string{"validate", "request.json", "missing-citations.json"}, 1, "", "INVALID: result.citations: complete result requires at least one citation\n"},
		{"invalid disposition", []string{"validate", "request.json", "invalid-review.json"}, 1, "", "INVALID: result.review.disposition: expected one of: accepted, held, pending, rejected\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := invoke(tc.args...)
			if code != tc.exit || stdout != tc.stdout || stderr != tc.stderr {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}
