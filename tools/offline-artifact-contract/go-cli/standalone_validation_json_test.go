package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func expectedStandaloneJSON(kind string) string {
	return fmt.Sprintf(`{"contract_version":"1.0","document_kind":%q,"request_result_pair_checked":false,"research_verified":false,"structural_validation":"VALID"}`+"\n", kind)
}

func TestStandaloneValidationJSONControls(t *testing.T) {
	for _, tc := range []struct {
		command, file string
	}{
		{"validate-request", "request.json"},
		{"validate-result", "result.json"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			for _, args := range [][]string{{tc.command, fixture(tc.file), "--json", "extra"}, {tc.command, fixture(tc.file), "--unknown"}} {
				var stdout, stderr bytes.Buffer
				code := run(args, &stdout, &stderr)
				if code != 2 || stdout.Len() != 0 || stderr.String() != expectedUsage {
					t.Fatalf("arity exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
				}
			}
			writer := &failingOutput{}
			var stderr bytes.Buffer
			kind := tc.command[len("validate-"):]
			code := run([]string{tc.command, fixture(tc.file), "--json"}, writer, &stderr)
			want := fmt.Sprintf("cannot write %s validation result: injected output failure\n", kind)
			if code != 1 || writer.writes != 1 || stderr.String() != want {
				t.Fatalf("write failure exit=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
			}
		})
	}
}

func TestExecutableStandaloneValidationJSON(t *testing.T) {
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
	for _, tc := range []struct {
		command, file, kind string
		valid               bool
	}{
		{"validate-request", "request.json", "request", true},
		{"validate-request", "missing-id.json", "request", false},
		{"validate-request", "malformed.json", "request", false},
		{"validate-result", "result.json", "result", true},
		{"validate-result", "id-mismatch.json", "result", true},
		{"validate-result", "incomplete-empty.json", "result", true},
		{"validate-result", "unavailable-empty.json", "result", true},
		{"validate-result", "missing-citations.json", "result", false},
		{"validate-result", "invalid-review.json", "result", false},
		{"validate-result", "malformed.json", "result", false},
	} {
		t.Run(tc.command+"/"+tc.file, func(t *testing.T) {
			data, err := os.ReadFile(fixture(tc.file))
			if err != nil {
				t.Fatal(err)
			}
			const operand = "document.json"
			path := filepath.Join(dir, operand)
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := invoke(tc.command, operand, "--json")
			if tc.valid {
				if code != 0 || stdout != expectedStandaloneJSON(tc.kind) || stderr != "" {
					t.Fatalf("success exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			} else {
				oldCode, oldStdout, oldStderr := invoke(tc.command, operand)
				if code != 1 || oldCode != 1 || stdout != "" || oldStdout != "" || stderr != oldStderr {
					t.Fatalf("invalid output differs: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, after) {
				t.Fatalf("input changed: %v", err)
			}
		})
	}
}
