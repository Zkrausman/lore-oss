package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
	// Global help is an actual executable interface; verify the complete
	// usage syntax without requiring any artifact files.
	for _, flag := range []string{"--help", "-h"} {
		if code, stdout, stderr := invoke(flag); code != 0 || stdout != expectedHelp || stderr != "" {
			t.Fatalf("global help exit=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	}
	// Before copying any inputs, the schema reference must work with only
	// the executable present.
	for _, args := range [][]string{{"schema"}, {"schema", "--help"}, {"schema", "-h"}} {
		if code, stdout, stderr := invoke(args...); code != 0 || stdout != expectedSchemaReference || stderr != "" {
			t.Fatalf("schema exit=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	}
	if code, stdout, stderr := invoke("schema", "--json"); code != 0 || stdout != schemaReferenceJSON+"\n" || stderr != "" {
		t.Fatalf("schema JSON exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	if code, stdout, stderr := invoke("validate-request", "--help"); code != 0 || stdout != expectedRequestHelp || stderr != "" {
		t.Fatalf("request help exit=%d stdout=%q stderr=%q", code, stdout, stderr)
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

func TestSchemaJSONReferenceFields(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"schema", "--json"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	var actual, expected map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &actual); err != nil {
		t.Fatal(err)
	}
	const want = `{
		"reference_kind":"structural_field_reference","reference_version":"1.0","contract_version":"1.0",
		"reference_only":true,"verifies_research":false,"establishes_acceptance":false,
		"common_rules":{"single_utf8_json_object":true,"unknown_fields_allowed":false,"duplicate_keys_allowed":false,
			"invalid_unicode_allowed":false,"required_fields_exact":true,"nonblank_text":"not empty or whitespace-only",
			"request_id_pattern":"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$","matching_request_id_required_for_pair":true},
		"request_fields":{"schema_version":{"type":"string","value":"1.0"},"request_id":{"type":"string","rule":"request_id_pattern"},
			"prompt":{"type":"string","nonblank":true}},
		"result_fields":{"schema_version":{"type":"string","value":"1.0"},"request_id":{"type":"string","rule":"request_id_pattern"},
			"status":{"type":"string","allowed":["complete","incomplete","unavailable"]},"summary":{"type":"string","nonblank":true},
			"citations":{"type":"array","item_type":"object","item_fields":{"title":{"type":"string","nonblank":true},
				"reference":{"type":"string","nonblank":true}},"minimum_rows":{"complete":1,"incomplete":0,"unavailable":0},
				"repeated_references_allowed":true},
			"review":{"type":"object","fields":{"disposition":{"type":"string","allowed":["accepted","held","pending","rejected"]},
				"note":{"type":"string","nonblank":true}}}}
	}`
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("unexpected reference: %s", stdout.String())
	}

	common := actual["common_rules"].(map[string]any)
	if common["request_id_pattern"] != identifierPattern.String() || actual["contract_version"] != contractVersion {
		t.Fatal("reference version or ID pattern differs from validator")
	}
	// Exercise every stated enumeration and its citation minimum against
	// the actual result-only validator using fictional fixture copies.
	resultFields := actual["result_fields"].(map[string]any)
	statuses := resultFields["status"].(map[string]any)["allowed"].([]any)
	reviewFields := resultFields["review"].(map[string]any)["fields"].(map[string]any)
	dispositions := reviewFields["disposition"].(map[string]any)["allowed"].([]any)
	minimum := resultFields["citations"].(map[string]any)["minimum_rows"].(map[string]any)
	data, err := os.ReadFile(fixture("result.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range statuses {
		for _, disposition := range dispositions {
			var res map[string]any
			if err := json.Unmarshal(data, &res); err != nil {
				t.Fatal(err)
			}
			res["status"] = state
			res["review"].(map[string]any)["disposition"] = disposition
			if minimum[state.(string)] == float64(0) {
				res["citations"] = []any{}
			}
			if err := validateResult(res, nil); err != nil {
				t.Fatalf("%s/%s: %v", state, disposition, err)
			}
			res["citations"] = []any{}
			err := validateResult(res, nil)
			if (err != nil) != (minimum[state.(string)] != float64(0)) {
				t.Fatalf("citation minimum differs for %s: %v", state, err)
			}
		}
	}
}

func TestSchemaJSONReferenceControls(t *testing.T) {
	for _, args := range [][]string{{"schema", "--json", "extra"}, {"schema", "--json", "--help"}, {"schema", "--unknown"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.String() != expectedUsage {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}
	writer := &failingOutput{}
	var stderr bytes.Buffer
	if code := run([]string{"schema", "--json"}, writer, &stderr); code != 1 || writer.writes != 1 || stderr.String() != "cannot write help: injected output failure\n" {
		t.Fatalf("write error exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
}
