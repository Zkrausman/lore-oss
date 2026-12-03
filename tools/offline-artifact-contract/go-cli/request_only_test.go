package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

const requestOnlySuccess = "VALID: structural request only; conforms to schema 1.0; research not verified\n"

func TestValidateRequestCommand(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		exit       int
		stdout     string
		diagnostic string
		prefix     bool
	}{
		{"valid request without result", []string{"validate-request", fixture("request.json")}, 0, requestOnlySuccess, "", false},
		{"malformed request", []string{"validate-request", fixture("malformed.json")}, 1, "", "INVALID: request: cannot read JSON:", true},
		{"wrong request schema", []string{"validate-request", filepath.Join("testdata", "request-wrong-version.json")}, 1, "", "INVALID: request.schema_version: expected version '1.0'\n", false},
		{"missing request ID", []string{"validate-request", fixture("missing-id.json")}, 1, "", "INVALID: request: missing required field(s): request_id\n", false},
		{"missing argument", []string{"validate-request"}, 2, "", expectedUsage, false},
		{"extra argument", []string{"validate-request", fixture("request.json"), fixture("result.json")}, 2, "", expectedUsage, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run(tc.args, &stdout, &stderr)
			if exit != tc.exit || stdout.String() != tc.stdout {
				t.Fatalf("exit=%d want=%d stdout=%q want=%q", exit, tc.exit, stdout.String(), tc.stdout)
			}
			if tc.prefix {
				if !strings.HasPrefix(stderr.String(), tc.diagnostic) {
					t.Fatalf("stderr=%q want prefix=%q", stderr.String(), tc.diagnostic)
				}
			} else if stderr.String() != tc.diagnostic {
				t.Fatalf("stderr=%q want=%q", stderr.String(), tc.diagnostic)
			}
		})
	}
}

func TestValidateRequestOutputFailure(t *testing.T) {
	stdout := &failingOutput{}
	var stderr bytes.Buffer
	exit := run([]string{"validate-request", fixture("request.json")}, stdout, &stderr)
	if exit != 1 || stdout.writes != 1 || stderr.String() != "cannot write request validation result: injected output failure\n" {
		t.Fatalf("exit=%d writes=%d stderr=%q", exit, stdout.writes, stderr.String())
	}
}
