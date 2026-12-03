package main

import (
	"bytes"
	"errors"
	"testing"
)

type failingOutput struct {
	writes int
}

func (f *failingOutput) Write(_ []byte) (int, error) {
	f.writes++
	return 0, errors.New("injected output failure")
}

func TestStdoutWriteFailure(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		diagnostic string
	}{
		{"long help", []string{"--help"}, "cannot write help: injected output failure\n"},
		{"command help", []string{"validate-request", "--help"}, "cannot write help: injected output failure\n"},
		{"short help", []string{"-h"}, "cannot write help: injected output failure\n"},
		{"valid validation", []string{"validate", fixture("request.json"), fixture("result.json")}, "cannot write validation result: injected output failure\n"},
		{"receipt existing failure control", []string{"receipt", fixture("request.json"), fixture("result.json")}, "cannot write receipt: injected output failure\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout := &failingOutput{}
			var stderr bytes.Buffer
			exit := run(tc.args, stdout, &stderr)
			if exit != 1 || stderr.String() != tc.diagnostic {
				t.Fatalf("exit=%d want=1; stderr=%q want=%q", exit, stderr.String(), tc.diagnostic)
			}
			if stdout.writes != 1 {
				t.Fatalf("stdout writes=%d want=1", stdout.writes)
			}
		})
	}
}
