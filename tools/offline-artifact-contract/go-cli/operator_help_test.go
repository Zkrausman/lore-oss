package main

import (
	"bytes"
	"testing"
)

func TestOperatorHelpArtifactOutputControls(t *testing.T) {
	const exactReceipt = `{"contract_version":"1.0","diagnostic":null,"receipt_version":"1.0","request_id":"fiction-001","request_sha256":"8f2ac2c8e081ab78efbb0e930309e3ed83dd5d6c031f7292931e7e3da80cb7b4","research_verified":false,"result_sha256":"d25b00515b4258d00a692e5172b5620692e71a370a261e24e5a266c4e10880a7","structural_validation":"VALID","supplied_review_disposition_unverified":"pending"}` + "\n"
	cases := []struct {
		name           string
		args           []string
		exit           int
		stdout, stderr string
	}{
		{"request-only success", []string{"validate-request", fixture("request.json")}, 0, requestOnlySuccess, ""},
		{"pair success", []string{"validate", fixture("request.json"), fixture("result.json")}, 0, validMessage, ""},
		{"invalid pair", []string{"validate", fixture("missing-id.json"), fixture("result.json")}, 1, "", "INVALID: request: missing required field(s): request_id\n"},
		{"machine-readable receipt", []string{"receipt", fixture("request.json"), fixture("result.json")}, 0, exactReceipt, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run(tc.args, &stdout, &stderr)
			if exit != tc.exit || stdout.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want %d %q %q", exit, stdout.String(), stderr.String(), tc.exit, tc.stdout, tc.stderr)
			}
		})
	}
}
