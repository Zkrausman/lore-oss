package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const expectedUsage = "usage: lore-artifact <validate|receipt|summary> REQUEST.json RESULT.json\n       lore-artifact validate-request REQUEST.json\n       lore-artifact verify-receipt RECEIPT.json REQUEST.json RESULT.json\n"

const expectedHelp = `usage: lore-artifact validate-request REQUEST.json [--json]
       lore-artifact validate-result RESULT.json [--json]
       lore-artifact validate REQUEST.json RESULT.json [--json]
       lore-artifact receipt REQUEST.json RESULT.json
       lore-artifact verify-receipt RECEIPT.json REQUEST.json RESULT.json [--json]
       lore-artifact summary REQUEST.json RESULT.json [--distinct-references|--json]
       lore-artifact schema [--json]

Commands:
  validate-request  Check one local request; no result is required.
  validate-result   Check one local result; no request is required.
  validate          Check the structure and matching ID of a local request/result pair.
  receipt           Print a JSON structural receipt with input SHA-256 hashes.
  verify-receipt    Compare a saved valid structural receipt with local inputs.
  summary           Display structural metadata from a valid local pair.
  schema            Display the field-level schema 1.0 reference.

Use -h or --help alone or after any listed command.
Structural validation does not verify research or establish acceptance.
`

const expectedRequestHelp = "usage: lore-artifact validate-request REQUEST.json [--json]\n\nCheck one local request against schema 1.0. No result is required.\nPrints a structural validation message on success.\nAppend --json for a minimal structural-only, unpaired success record.\n\nStructural validation does not verify research or establish acceptance.\n"
const expectedPairHelp = "usage: lore-artifact validate REQUEST.json RESULT.json [--json]\n\nCheck the structure and matching ID of a local request/result pair.\nPrints a structural validation message on success.\nAppend --json for a minimal structural-only success record.\n\nStructural validation does not verify research or establish acceptance.\n"
const expectedReceiptHelp = "usage: lore-artifact receipt REQUEST.json RESULT.json\n\nPrint a JSON structural receipt with input SHA-256 hashes.\nAn invalid pair produces an INVALID receipt and exits with status 1.\n\nStructural validation does not verify research or establish acceptance.\n"
const expectedVerifyHelp = "usage: lore-artifact verify-receipt RECEIPT.json REQUEST.json RESULT.json [--json]\n\nCompare a saved valid structural receipt with the local request/result pair.\nPrints MATCH if the receipt matches; mismatches exit with status 1.\nAppend --json for a minimal local-receipt-match success record.\n\nStructural validation does not verify research or establish acceptance.\n"

func TestUsageContract(t *testing.T) {
	cases := []struct {
		name string
		args []string
		exit int
		help string
	}{
		{"missing subcommand", nil, 2, ""},
		{"unknown subcommand", []string{"unknown", "request.json", "result.json"}, 2, ""},
		{"missing both operands", []string{"validate"}, 2, ""},
		{"missing result operand", []string{"receipt", "request.json"}, 2, ""},
		{"extra operand", []string{"validate", "request.json", "result.json", "extra"}, 2, ""},
		{"long global help", []string{"--help"}, 0, expectedHelp},
		{"short global help", []string{"-h"}, 0, expectedHelp},
		{"validate long help", []string{"validate", "--help"}, 0, expectedPairHelp},
		{"validate short help", []string{"validate", "-h"}, 0, expectedPairHelp},
		{"request long help", []string{"validate-request", "--help"}, 0, expectedRequestHelp},
		{"request short help", []string{"validate-request", "-h"}, 0, expectedRequestHelp},
		{"receipt long help", []string{"receipt", "--help"}, 0, expectedReceiptHelp},
		{"receipt short help", []string{"receipt", "-h"}, 0, expectedReceiptHelp},
		{"verify long help", []string{"verify-receipt", "--help"}, 0, expectedVerifyHelp},
		{"verify short help", []string{"verify-receipt", "-h"}, 0, expectedVerifyHelp},
		{"unknown command with help", []string{"unknown", "--help"}, 2, ""},
		{"help with extra operand", []string{"validate-request", "--help", "extra"}, 2, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := run(tc.args, &stdout, &stderr)
			if exit != tc.exit {
				t.Fatalf("exit=%d want=%d", exit, tc.exit)
			}
			if exit == 0 {
				if stdout.String() != tc.help || stderr.Len() != 0 {
					t.Fatalf("unexpected help streams: stdout=%q stderr=%q", stdout.String(), stderr.String())
				}
			} else if stderr.String() != expectedUsage || stdout.Len() != 0 {
				t.Fatalf("unexpected usage-error streams: stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
		})
	}
}

func TestOrdinaryUTF8(t *testing.T) {
	cases := []struct {
		name, request, result, status, diagnostic, disposition string
		exit                                                   int
	}{
		{"literal text", "unicode-request.json", "unicode-result.json", "VALID", "", "pending", 0},
		{"escaped equivalent", "unicode-request-escaped.json", "unicode-result-escaped.json", "VALID", "", "pending", 0},
		{"Unicode whitespace summary", "unicode-request.json", "unicode-whitespace-summary.json", "INVALID", "result.summary: expected non-empty string", "pending", 1},
		{"Unicode supplied invalid disposition", "unicode-request.json", "unicode-invalid-disposition.json", "INVALID", "result.review.disposition: expected one of: accepted, held, pending, rejected", "架空", 1},
	}
	var literalRequestHash, literalResultHash string
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, result := filepath.Join("testdata", tc.request), filepath.Join("testdata", tc.result)
			var stdout, stderr bytes.Buffer
			exit := run([]string{"validate", request, result}, &stdout, &stderr)
			if exit != tc.exit {
				t.Fatalf("validator exit=%d want=%d", exit, tc.exit)
			}
			if tc.exit == 0 {
				if stdout.String() != validMessage || stderr.Len() != 0 {
					t.Fatalf("unexpected validator streams: %q %q", stdout.String(), stderr.String())
				}
			} else if stdout.Len() != 0 || stderr.String() != "INVALID: "+tc.diagnostic+"\n" {
				t.Fatalf("unexpected validator streams: %q %q", stdout.String(), stderr.String())
			}
			stdout.Reset()
			stderr.Reset()
			exit = run([]string{"receipt", request, result}, &stdout, &stderr)
			if exit != tc.exit || stderr.Len() != 0 {
				t.Fatalf("receipt exit=%d stderr=%q", exit, stderr.String())
			}
			var record receiptRecord
			if err := json.Unmarshal(stdout.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record.ContractVersion != "1.0" || record.ReceiptVersion != "1.0" || record.ResearchVerified || record.StructuralValidation != tc.status {
				t.Fatalf("unexpected receipt: %+v", record)
			}
			checkOptional(t, "ID", record.RequestID, nullable("fiction-unicode-001"))
			checkOptional(t, "diagnostic", record.Diagnostic, nullable(tc.diagnostic))
			checkOptional(t, "disposition", record.SuppliedReviewDispositionUnverified, nullable(tc.disposition))
			requestBytes, err := os.ReadFile(request)
			if err != nil {
				t.Fatal(err)
			}
			resultBytes, err := os.ReadFile(result)
			if err != nil {
				t.Fatal(err)
			}
			checkOptional(t, "request digest", record.RequestSHA256, nullable(fmt.Sprintf("%x", sha256.Sum256(requestBytes))))
			checkOptional(t, "result digest", record.ResultSHA256, nullable(fmt.Sprintf("%x", sha256.Sum256(resultBytes))))
			if tc.name == "literal text" {
				literalRequestHash, literalResultHash = *record.RequestSHA256, *record.ResultSHA256
			}
			if tc.name == "escaped equivalent" {
				if *record.RequestSHA256 == literalRequestHash || *record.ResultSHA256 == literalResultHash {
					t.Fatal("escaped equivalent inputs must retain distinct byte identities")
				}
				for _, pair := range [][2]string{{"unicode-request.json", tc.request}, {"unicode-result.json", tc.result}} {
					var literal, escaped any
					literalBytes, err := os.ReadFile(filepath.Join("testdata", pair[0]))
					if err != nil {
						t.Fatal(err)
					}
					escapedBytes, err := os.ReadFile(filepath.Join("testdata", pair[1]))
					if err != nil {
						t.Fatal(err)
					}
					if err = json.Unmarshal(literalBytes, &literal); err != nil {
						t.Fatal(err)
					}
					if err = json.Unmarshal(escapedBytes, &escaped); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(literal, escaped) {
						t.Fatal("escaped fixture differs semantically")
					}
				}
			}
		})
	}
}
