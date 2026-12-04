package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestStructuralSummary(t *testing.T) {
	for _, tc := range []struct {
		name, result, status string
		count                int
	}{
		{"one citation", "result.json", "complete", 1},
		{"multiple citations", "complete-multiple.json", "complete", 2},
		{"incomplete empty citations", "incomplete-empty.json", "incomplete", 0},
		{"unavailable empty citations", "unavailable-empty.json", "unavailable", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run([]string{"summary", fixture("request.json"), fixture(tc.result)}, &stdout, &stderr)
			want := fmt.Sprintf("VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: %s\nSupplied citations: %d\nSupplied review disposition (unverified): pending\n", tc.status, tc.count)
			if exit != 0 || stdout.String() != want || stderr.Len() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
			}
		})
	}
}

func TestStructuralSummaryInvalid(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, request, result string
	}{
		{"empty request", empty, fixture("result.json")},
		{"empty result", fixture("request.json"), empty},
		{"mismatch", fixture("request.json"), fixture("id-mismatch.json")},
		{"invalid disposition", fixture("request.json"), fixture("invalid-review.json")},
		{"complete missing citations", fixture("request.json"), fixture("missing-citations.json")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr, previousStdout, previousStderr bytes.Buffer
			exit := run([]string{"summary", tc.request, tc.result}, &stdout, &stderr)
			previous := run([]string{"validate", tc.request, tc.result}, &previousStdout, &previousStderr)
			if exit != 1 || previous != 1 || stdout.Len() != 0 || previousStdout.Len() != 0 || stderr.String() != previousStderr.String() {
				t.Fatalf("exit=%d stdout=%q stderr=%q; validate=%d %q %q", exit, stdout.String(), stderr.String(), previous, previousStdout.String(), previousStderr.String())
			}
		})
	}
}

func TestStructuralSummarySuppliedAcceptanceNotVerified(t *testing.T) {
	data, err := os.ReadFile(fixture("result.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(path, bytes.Replace(data, []byte(`"pending"`), []byte(`"accepted"`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	exit := run([]string{"summary", fixture("request.json"), path}, &stdout, &stderr)
	const want = "VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: complete\nSupplied citations: 1\nSupplied review disposition (unverified): accepted\n"
	if exit != 0 || stdout.String() != want || stderr.Len() != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
	}
}

func TestStructuralSummaryUsage(t *testing.T) {
	const help = "usage: lore-artifact summary REQUEST.json RESULT.json\n\nValidate a local request/result pair and display its ID, supplied result status, citation count and supplied review disposition.\nDoes not display source content or verify supplied claims.\n\nStructural validation does not verify research or establish acceptance.\n"
	for _, tc := range []struct {
		name     string
		args     []string
		exit     int
		out, err string
	}{
		{"short help", []string{"summary", "-h"}, 0, help, ""},
		{"long help", []string{"summary", "--help"}, 0, help, ""},
		{"missing result", []string{"summary", fixture("request.json")}, 2, "", expectedUsage},
		{"extra argument", []string{"summary", fixture("request.json"), fixture("result.json"), "extra"}, 2, "", expectedUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run(tc.args, &stdout, &stderr)
			if exit != tc.exit || stdout.String() != tc.out || stderr.String() != tc.err {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
			}
		})
	}
}

func TestStructuralSummaryOutputFailure(t *testing.T) {
	stdout := &failingOutput{}
	var stderr bytes.Buffer
	exit := run([]string{"summary", fixture("request.json"), fixture("result.json")}, stdout, &stderr)
	if exit != 1 || stdout.writes != 1 || stderr.String() != "cannot write structural summary: injected output failure\n" {
		t.Fatalf("exit=%d writes=%d stderr=%q", exit, stdout.writes, stderr.String())
	}
}

func TestStructuralSummaryStatusDispositionMatrix(t *testing.T) {
	for _, state := range []struct {
		status, result string
		citations      int
	}{
		{"complete", "result.json", 1},
		{"incomplete", "incomplete-empty.json", 0},
		{"unavailable", "unavailable-empty.json", 0},
	} {
		for _, disposition := range []string{"pending", "accepted", "held", "rejected"} {
			t.Run(state.status+"/"+disposition, func(t *testing.T) {
				data, err := os.ReadFile(fixture(state.result))
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(t.TempDir(), "result.json")
				data = bytes.Replace(data, []byte(`"pending"`), []byte(fmt.Sprintf("%q", disposition)), 1)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				var stdout, stderr bytes.Buffer
				exit := run([]string{"summary", fixture("request.json"), path}, &stdout, &stderr)
				want := fmt.Sprintf("VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: %s\nSupplied citations: %d\nSupplied review disposition (unverified): %s\n", state.status, state.citations, disposition)
				if exit != 0 || stdout.String() != want || stderr.Len() != 0 {
					t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
				}
			})
		}
	}
}
