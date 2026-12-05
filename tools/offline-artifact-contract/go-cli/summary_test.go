package main

import (
	"bytes"
	"encoding/json"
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
	const help = "usage: lore-artifact summary REQUEST.json RESULT.json [--distinct-references|--json]\n\nValidate a local request/result pair and display its ID, supplied result status, citation count and supplied review disposition.\nAppend --distinct-references for separate text counts, or --json for structured metadata with both counts.\nDoes not display source content or verify supplied claims.\n\nStructural validation does not verify research or establish acceptance.\n"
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

func TestSummaryDistinctReferenceStrings(t *testing.T) {
	for _, tc := range []struct {
		name       string
		references []string
		distinct   int
	}{
		{"repeated reference different titles", []string{"fiction:one", "fiction:one", "fiction:two"}, 2},
		{"unique references", []string{"fiction:one", "fiction:two"}, 2},
		{"case and whitespace are distinct", []string{"fiction:one", "Fiction:one", "fiction:one "}, 3},
		{"zero citations", []string{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(fixture("result.json"))
			if err != nil {
				t.Fatal(err)
			}
			var result map[string]any
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			rows := make([]map[string]string, 0, len(tc.references))
			for i, ref := range tc.references {
				rows = append(rows, map[string]string{"title": fmt.Sprintf("Fictional title %d", i), "reference": ref})
			}
			result["citations"] = rows
			status := "complete"
			if len(rows) == 0 {
				status = "incomplete"
				result["status"] = status
			}
			data, err = json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "result.json")
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			args := []string{"summary", fixture("request.json"), path}
			prefix := fmt.Sprintf("VALID: structural summary only; research not verified\nRequest ID: fiction-001\nSupplied result status: %s\n", status)
			const suffix = "Supplied review disposition (unverified): pending\n"
			code := run(args, &stdout, &stderr)
			want := prefix + fmt.Sprintf("Supplied citations: %d\n", len(rows)) + suffix
			if code != 0 || stdout.String() != want || stderr.Len() != 0 {
				t.Fatalf("default exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			stdout.Reset()
			stderr.Reset()
			code = run(append(args, "--distinct-references"), &stdout, &stderr)
			want = prefix + fmt.Sprintf("Supplied citation rows: %d\nDistinct supplied reference strings: %d\n", len(rows), tc.distinct) + suffix
			if code != 0 || stdout.String() != want || stderr.Len() != 0 {
				t.Fatalf("distinct exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, after) {
				t.Fatalf("input changed: %v", err)
			}
		})
	}
}

func TestSummaryDistinctReferenceInvalid(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args       []string
		exit       int
		diagnostic string
	}{
		{"invalid pair", []string{"summary", fixture("request.json"), fixture("id-mismatch.json"), "--distinct-references"}, 1, "INVALID: result.request_id: does not match request.request_id\n"},
		{"complete without citation", []string{"summary", fixture("request.json"), fixture("missing-citations.json"), "--distinct-references"}, 1, "INVALID: result.citations: complete result requires at least one citation\n"},
		{"unknown flag", []string{"summary", fixture("request.json"), fixture("result.json"), "--unknown"}, 2, expectedUsage},
		{"duplicate flag", []string{"summary", fixture("request.json"), fixture("result.json"), "--distinct-references", "--distinct-references"}, 2, expectedUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.exit || stdout.Len() != 0 || stderr.String() != tc.diagnostic {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestSummaryJSONMetadataOnly(t *testing.T) {
	for _, tc := range []struct {
		name, fixtureName, status, disposition string
		rows, distinct                         int
		repeat                                 bool
	}{
		{"complete", "result.json", "complete", "pending", 1, 1, false},
		{"unique", "complete-multiple.json", "complete", "pending", 2, 2, false},
		{"repeated accepted unverified", "result.json", "complete", "accepted", 2, 1, true},
		{"incomplete", "incomplete-empty.json", "incomplete", "pending", 0, 0, false},
		{"unavailable", "unavailable-empty.json", "unavailable", "pending", 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fixture(tc.fixtureName)
			if tc.repeat {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var result map[string]any
				if err := json.Unmarshal(data, &result); err != nil {
					t.Fatal(err)
				}
				rows := result["citations"].([]any)
				result["citations"] = append(rows, map[string]any{"title": "Second fictional citation", "reference": rows[0].(map[string]any)["reference"]})
				result["review"].(map[string]any)["disposition"] = "accepted"
				data, err = json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(t.TempDir(), "result.json")
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			code := run([]string{"summary", fixture("request.json"), path, "--json"}, &stdout, &stderr)
			want := fmt.Sprintf(`{"contract_version":"1.0","distinct_supplied_reference_strings":%d,"request_id":"fiction-001","research_verified":false,"structural_validation":"VALID","summary_version":"1.0","supplied_citation_rows":%d,"supplied_result_status":%q,"supplied_review_disposition_unverified":%q}`+"\n", tc.distinct, tc.rows, tc.status, tc.disposition)
			if code != 0 || stdout.String() != want || stderr.Len() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestSummaryJSONControls(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		exit       int
		diagnostic string
	}{
		{[]string{"summary", fixture("request.json"), fixture("id-mismatch.json"), "--json"}, 1, "INVALID: result.request_id: does not match request.request_id\n"},
		{[]string{"summary", fixture("request.json"), fixture("missing-citations.json"), "--json"}, 1, "INVALID: result.citations: complete result requires at least one citation\n"},
		{[]string{"summary", fixture("request.json"), fixture("result.json"), "--json", "--distinct-references"}, 2, expectedUsage},
		{[]string{"summary", fixture("request.json"), fixture("result.json"), "--json", "--json"}, 2, expectedUsage},
	} {
		var stdout, stderr bytes.Buffer
		code := run(tc.args, &stdout, &stderr)
		if code != tc.exit || stdout.Len() != 0 || stderr.String() != tc.diagnostic {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", tc.args, code, stdout.String(), stderr.String())
		}
	}
	writer := &failingOutput{}
	var stderr bytes.Buffer
	code := run([]string{"summary", fixture("request.json"), fixture("result.json"), "--json"}, writer, &stderr)
	if code != 1 || writer.writes != 1 || stderr.String() != "cannot write structural summary: injected output failure\n" {
		t.Fatalf("write failure exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
}
