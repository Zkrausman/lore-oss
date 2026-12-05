// Human-invoked, local-only validator and artifact receipt.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const contractVersion = "1.0"

var identifierPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")

func invalid(location, reason string) error {
	return fmt.Errorf("%s: %s", location, reason)
}

// Decode with unique object keys without losing JSON type information.
func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := make(map[string]any)
		var duplicate *string
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("expected object key")
			}
			if _, exists := object[key]; exists && duplicate == nil {
				copy := key
				duplicate = &copy
			}
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		end, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		if end != json.Delim('}') {
			return nil, fmt.Errorf("expected object end")
		}
		if duplicate != nil {
			return nil, invalid("JSON", fmt.Sprintf("duplicate key %q", *duplicate))
		}
		return object, nil
	case json.Delim('['):
		array := []any{}
		for decoder.More() {
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		end, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		if end != json.Delim(']') {
			return nil, fmt.Errorf("expected array end")
		}
		return array, nil
	default:
		return token, nil
	}
}

// encoding/json replaces isolated UTF-16 surrogate escapes with U+FFFD.
// Inspect the original, syntactically decoded JSON strings before returning
// any decoded fields, so invalid scalar text cannot silently change identity.
func unicodeEscapeAt(data []byte, at int) (uint16, bool) {
	if at < 0 || at+6 > len(data) || data[at] != '\\' || data[at+1] != 'u' {
		return 0, false
	}
	var decoded [2]byte
	if _, err := hex.Decode(decoded[:], data[at+2:at+6]); err != nil {
		return 0, false
	}
	return uint16(decoded[0])<<8 | uint16(decoded[1]), true
}

func rejectUnpairedSurrogateEscapes(data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		if data[i] == '"' {
			inString = !inString
			continue
		}
		if !inString || data[i] != '\\' {
			continue
		}
		if i+1 >= len(data) {
			return fmt.Errorf("invalid JSON string escape")
		}
		if data[i+1] != 'u' {
			// Escaped quotes and backslashes are literal text, not delimiters
			// or the beginning of a Unicode escape.
			i++
			continue
		}
		code, ok := unicodeEscapeAt(data, i)
		if !ok {
			return fmt.Errorf("invalid Unicode escape")
		}
		switch {
		case code >= 0xd800 && code <= 0xdbff:
			low, ok := unicodeEscapeAt(data, i+6)
			if !ok || low < 0xdc00 || low > 0xdfff {
				return fmt.Errorf("unpaired Unicode surrogate escape")
			}
			i += 11 // Consume both adjacent six-byte escapes.
		case code >= 0xdc00 && code <= 0xdfff:
			return fmt.Errorf("unpaired Unicode surrogate escape")
		default:
			i += 5
		}
	}
	return nil
}

func parseInput(data []byte, label string) (any, error) {
	if !utf8.Valid(data) {
		return nil, invalid(label, "cannot read JSON: invalid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeValue(decoder)
	if err == nil {
		_, extraErr := decoder.Token()
		switch extraErr {
		case io.EOF:
		case nil:
			err = fmt.Errorf("unexpected additional JSON value")
		default:
			err = extraErr
		}
	}
	if err == nil {
		err = rejectUnpairedSurrogateEscapes(data)
	}
	if err != nil {
		// The decoder's syntax error text can include an offending input
		// character. Return role and byte context without echoing it.
		switch err {
		case io.EOF, io.ErrUnexpectedEOF:
			return nil, invalid(label, fmt.Sprintf("cannot read JSON: unexpected end of JSON at byte offset %d", len(data)))
		}
		if _, ok := err.(*json.SyntaxError); ok {
			return nil, invalid(label, fmt.Sprintf("cannot read JSON: malformed JSON at or after byte offset %d", decoder.InputOffset()))
		}
		return nil, invalid(label, "cannot read JSON: "+err.Error())
	}
	return value, nil
}

func loadInput(path, label string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, invalid(label, "cannot read JSON: "+err.Error())
	}
	return parseInput(data, label)
}

func objectFields(value any, location string, fields ...string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, invalid(location, "expected object")
	}
	allowed := make(map[string]bool, len(fields))
	missing := []string{}
	extra := []string{}
	for _, field := range fields {
		allowed[field] = true
		if _, exists := object[field]; !exists {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, invalid(location, "missing required field(s): "+strings.Join(missing, ", "))
	}
	for field := range object {
		if !allowed[field] {
			extra = append(extra, field)
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		return nil, invalid(location, "unknown field(s): "+strings.Join(extra, ", "))
	}
	return object, nil
}

func nonempty(value any, location string) error {
	text, ok := value.(string)
	// Python str.strip includes these four C0 separators in addition to Unicode White_Space.
	if !ok || strings.TrimFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
	}) == "" {
		return invalid(location, "expected non-empty string")
	}
	return nil
}

func enumeration(value any, location string, choices ...string) error {
	text, ok := value.(string)
	if ok {
		for _, choice := range choices {
			if text == choice {
				return nil
			}
		}
	}
	return invalid(location, "expected one of: "+strings.Join(choices, ", "))
}

func validID(value any) bool {
	text, ok := value.(string)
	return ok && identifierPattern.MatchString(text)
}

func common(object map[string]any, location string) error {
	version, ok := object["schema_version"].(string)
	if !ok || version != contractVersion {
		return invalid(location+".schema_version", "expected version '1.0'")
	}
	if !validID(object["request_id"]) {
		return invalid(location+".request_id", "expected 1–64 ASCII letters, digits, dots, underscores or hyphens, starting with a letter or digit")
	}
	return nil
}

func validateRequest(request any) (map[string]any, error) {
	req, err := objectFields(request, "request", "schema_version", "request_id", "prompt")
	if err != nil {
		return nil, err
	}
	if err = common(req, "request"); err != nil {
		return nil, err
	}
	if err = nonempty(req["prompt"], "request.prompt"); err != nil {
		return nil, err
	}
	return req, nil
}

func validate(request, result any) error {
	req, err := validateRequest(request)
	if err != nil {
		return err
	}
	requestID := req["request_id"].(string)
	return validateResult(result, &requestID)
}

// A nil expected ID checks the result alone; pairs retain the matching-ID
// check at its existing position before the remaining result fields.
func validateResult(result any, expectedID *string) error {
	res, err := objectFields(result, "result", "schema_version", "request_id", "status",
		"summary", "citations", "review")
	if err != nil {
		return err
	}
	if err = common(res, "result"); err != nil {
		return err
	}
	if expectedID != nil && *expectedID != res["request_id"].(string) {
		return invalid("result.request_id", "does not match request.request_id")
	}
	if err = enumeration(res["status"], "result.status", "complete", "incomplete", "unavailable"); err != nil {
		return err
	}
	if err = nonempty(res["summary"], "result.summary"); err != nil {
		return err
	}
	citations, ok := res["citations"].([]any)
	if !ok {
		return invalid("result.citations", "expected array")
	}
	if res["status"] == "complete" && len(citations) == 0 {
		return invalid("result.citations", "complete result requires at least one citation")
	}
	for index, citation := range citations {
		label := fmt.Sprintf("result.citations[%d]", index)
		item, err := objectFields(citation, label, "title", "reference")
		if err != nil {
			return err
		}
		if err = nonempty(item["title"], label+".title"); err != nil {
			return err
		}
		if err = nonempty(item["reference"], label+".reference"); err != nil {
			return err
		}
	}
	review, err := objectFields(res["review"], "result.review", "disposition", "note")
	if err != nil {
		return err
	}
	if err = enumeration(review["disposition"], "result.review.disposition", "accepted", "held", "pending", "rejected"); err != nil {
		return err
	}
	return nonempty(review["note"], "result.review.note")
}

func loadValidatedPair(requestPath, resultPath string) (map[string]any, error) {
	request, err := loadInput(requestPath, "request")
	if err != nil {
		return nil, err
	}
	result, err := loadInput(resultPath, "result")
	if err != nil {
		return nil, err
	}
	if err := validate(request, result); err != nil {
		return nil, err
	}
	return result.(map[string]any), nil
}

func validatePair(requestPath, resultPath string) error {
	_, err := loadValidatedPair(requestPath, resultPath)
	return err
}

// Fields are explicitly nullable, not omitted. Their order makes output stable.
type receiptRecord struct {
	ContractVersion                     string  `json:"contract_version"`
	Diagnostic                          *string `json:"diagnostic"`
	ReceiptVersion                      string  `json:"receipt_version"`
	RequestID                           *string `json:"request_id"`
	RequestSHA256                       *string `json:"request_sha256"`
	ResearchVerified                    bool    `json:"research_verified"`
	ResultSHA256                        *string `json:"result_sha256"`
	StructuralValidation                string  `json:"structural_validation"`
	SuppliedReviewDispositionUnverified *string `json:"supplied_review_disposition_unverified"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readReceiptInput(path, label string, slot **string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, invalid(label, "cannot read input: "+err.Error())
	}
	hash := digest(data)
	*slot = &hash
	return data, nil
}

// Ordering is intentional: read and hash both, then parse/extract request,
// parse/extract result, then validate; stop and retain only reached fields.
func fillReceipt(record *receiptRecord, requestPath, resultPath string) error {
	requestBytes, err := readReceiptInput(requestPath, "request", &record.RequestSHA256)
	if err != nil {
		return err
	}
	resultBytes, err := readReceiptInput(resultPath, "result", &record.ResultSHA256)
	if err != nil {
		return err
	}
	request, err := parseInput(requestBytes, "request")
	if err != nil {
		return err
	}
	if object, ok := request.(map[string]any); ok && validID(object["request_id"]) {
		id := object["request_id"].(string)
		record.RequestID = &id
	}
	result, err := parseInput(resultBytes, "result")
	if err != nil {
		return err
	}
	if object, ok := result.(map[string]any); ok {
		if review, ok := object["review"].(map[string]any); ok {
			if disposition, ok := review["disposition"].(string); ok {
				record.SuppliedReviewDispositionUnverified = &disposition
			}
		}
	}
	return validate(request, result)
}

// Describe only field names, never saved or recomputed values. Category order
// is fixed and key order inside each category is sorted before quoting.
func receiptMismatchDetail(saved, expected any) string {
	savedFields, ok := saved.(map[string]any)
	if !ok {
		return "expected object"
	}
	expectedFields := expected.(map[string]any) // generated receiptRecord object
	var missing, extra, differing []string
	for key, want := range expectedFields {
		got, exists := savedFields[key]
		if !exists {
			missing = append(missing, key)
		} else if !reflect.DeepEqual(got, want) {
			differing = append(differing, key)
		}
	}
	for key := range savedFields {
		if _, exists := expectedFields[key]; !exists {
			extra = append(extra, key)
		}
	}
	var details []string
	for _, group := range []struct {
		label  string
		fields []string
	}{{"missing fields", missing}, {"extra fields", extra}, {"differing fields", differing}} {
		if len(group.fields) == 0 {
			continue
		}
		sort.Strings(group.fields)
		for i, key := range group.fields {
			group.fields[i] = fmt.Sprintf("%q", key)
		}
		details = append(details, group.label+": "+strings.Join(group.fields, ", "))
	}
	return strings.Join(details, "; ")
}

// Compare a saved valid receipt with the structural facts recomputed from
// the two manually supplied local files. A match does not prove provenance.
func verifyReceipt(receiptPath, requestPath, resultPath string) error {
	saved, err := loadInput(receiptPath, "receipt")
	if err != nil {
		return err
	}
	record := receiptRecord{
		ContractVersion:      contractVersion,
		ReceiptVersion:       "1.0",
		StructuralValidation: "VALID",
	}
	if err := fillReceipt(&record, requestPath, resultPath); err != nil {
		return err
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	expected, err := parseInput(encoded, "expected receipt")
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(saved, expected) {
		return invalid("receipt", "receipt does not match local inputs: "+receiptMismatchDetail(saved, expected))
	}
	return nil
}

const schemaHelp = `usage: lore-artifact schema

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
not verify citations, research claims or establish acceptance.`

// Static descriptive reference, not an executable JSON Schema.
const schemaReferenceJSON = `{
  "reference_kind": "structural_field_reference",
  "reference_version": "1.0",
  "contract_version": "1.0",
  "reference_only": true,
  "verifies_research": false,
  "establishes_acceptance": false,
  "common_rules": {
    "single_utf8_json_object": true,
    "unknown_fields_allowed": false,
    "duplicate_keys_allowed": false,
    "invalid_unicode_allowed": false,
    "required_fields_exact": true,
    "nonblank_text": "not empty or whitespace-only",
    "request_id_pattern": "^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$",
    "matching_request_id_required_for_pair": true
  },
  "request_fields": {
    "schema_version": {"type": "string", "value": "1.0"},
    "request_id": {"type": "string", "rule": "request_id_pattern"},
    "prompt": {"type": "string", "nonblank": true}
  },
  "result_fields": {
    "schema_version": {"type": "string", "value": "1.0"},
    "request_id": {"type": "string", "rule": "request_id_pattern"},
    "status": {"type": "string", "allowed": ["complete", "incomplete", "unavailable"]},
    "summary": {"type": "string", "nonblank": true},
    "citations": {
      "type": "array",
      "item_type": "object",
      "item_fields": {
        "title": {"type": "string", "nonblank": true},
        "reference": {"type": "string", "nonblank": true}
      },
      "minimum_rows": {"complete": 1, "incomplete": 0, "unavailable": 0},
      "repeated_references_allowed": true
    },
    "review": {
      "type": "object",
      "fields": {
        "disposition": {"type": "string", "allowed": ["accepted", "held", "pending", "rejected"]},
        "note": {"type": "string", "nonblank": true}
      }
    }
  }
}`

// Recognize help only in its explicit one- or two-argument forms.
// Paths with these literal names may be supplied as ./-h or ./--help.
func wantsHelp(args []string) bool {
	isHelp := func(arg string) bool { return arg == "-h" || arg == "--help" }
	if len(args) == 1 {
		return isHelp(args[0]) || args[0] == "schema"
	}
	if len(args) == 2 && args[0] == "schema" && args[1] == "--json" {
		return true
	}
	if len(args) == 2 && isHelp(args[1]) {
		switch args[0] {
		case "validate-request", "validate-result", "validate", "receipt", "verify-receipt", "summary", "schema":
			return true
		}
	}
	return false
}

func writeStandaloneValidationJSON(stdout io.Writer, kind string) error {
	return json.NewEncoder(stdout).Encode(map[string]any{
		"contract_version":            contractVersion,
		"document_kind":               kind,
		"structural_validation":       "VALID",
		"research_verified":           false,
		"request_result_pair_checked": false,
	})
}

func writePairCheckJSON(stdout io.Writer, comparedReceipt bool) error {
	record := map[string]any{
		"contract_version":            contractVersion,
		"check_kind":                  "request_result_pair",
		"structural_validation":       "VALID",
		"request_result_pair_checked": true,
		"research_verified":           false,
	}
	if comparedReceipt {
		record["check_kind"] = "local_receipt_comparison"
		record["local_receipt_match"] = true
	}
	return json.NewEncoder(stdout).Encode(record)
}

func run(args []string, stdout, stderr io.Writer) int {
	const usage = "usage: lore-artifact <validate|receipt|summary> REQUEST.json RESULT.json\n       lore-artifact validate-request REQUEST.json\n       lore-artifact verify-receipt RECEIPT.json REQUEST.json RESULT.json"
	// Keep the historical usage-error diagnostic unchanged. Explicit help
	// lists the complete command surface, including optional output modes.
	const help = `usage: lore-artifact validate-request REQUEST.json [--json]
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
Structural validation does not verify research or establish acceptance.`
	if wantsHelp(args) {
		text := help
		if args[0] == "schema" {
			text = schemaHelp
			if len(args) == 2 && args[1] == "--json" {
				text = schemaReferenceJSON
			}
		} else if len(args) == 2 {
			switch args[0] {
			case "validate-request":
				text = "usage: lore-artifact validate-request REQUEST.json [--json]\n\nCheck one local request against schema 1.0. No result is required.\nPrints a structural validation message on success.\nAppend --json for a minimal structural-only, unpaired success record."
			case "validate-result":
				text = "usage: lore-artifact validate-result RESULT.json [--json]\n\nCheck one local result against schema 1.0. No request is required.\nDoes not check whether the request ID matches a request.\nAppend --json for a minimal structural-only, unpaired success record."
			case "validate":
				text = "usage: lore-artifact validate REQUEST.json RESULT.json [--json]\n\nCheck the structure and matching ID of a local request/result pair.\nPrints a structural validation message on success.\nAppend --json for a minimal structural-only success record."
			case "receipt":
				text = "usage: lore-artifact receipt REQUEST.json RESULT.json\n\nPrint a JSON structural receipt with input SHA-256 hashes.\nAn invalid pair produces an INVALID receipt and exits with status 1."
			case "summary":
				text = "usage: lore-artifact summary REQUEST.json RESULT.json [--distinct-references|--json]\n\nValidate a local request/result pair and display its ID, supplied result status, citation count and supplied review disposition.\nAppend --distinct-references for separate text counts, or --json for structured metadata with both counts.\nDoes not display source content or verify supplied claims."
			case "verify-receipt":
				text = "usage: lore-artifact verify-receipt RECEIPT.json REQUEST.json RESULT.json [--json]\n\nCompare a saved valid structural receipt with the local request/result pair.\nPrints MATCH if the receipt matches; mismatches exit with status 1.\nAppend --json for a minimal local-receipt-match success record."
			}
			text += "\n\nStructural validation does not verify research or establish acceptance."
		}
		if _, err := fmt.Fprintln(stdout, text); err != nil {
			fmt.Fprintln(stderr, "cannot write help:", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "validate-request" {
		jsonMode := len(args) == 3 && args[2] == "--json"
		if len(args) != 2 && !jsonMode {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		request, err := loadInput(args[1], "request")
		if err == nil {
			_, err = validateRequest(request)
		}
		if err != nil {
			fmt.Fprintln(stderr, "INVALID: "+err.Error())
			return 1
		}
		if jsonMode {
			err = writeStandaloneValidationJSON(stdout, "request")
		} else {
			_, err = fmt.Fprintln(stdout, "VALID: structural request only; conforms to schema 1.0; research not verified")
		}
		if err != nil {
			fmt.Fprintln(stderr, "cannot write request validation result:", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "validate-result" {
		jsonMode := len(args) == 3 && args[2] == "--json"
		if len(args) != 2 && !jsonMode {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		result, err := loadInput(args[1], "result")
		if err == nil {
			err = validateResult(result, nil)
		}
		if err != nil {
			fmt.Fprintln(stderr, "INVALID: "+err.Error())
			return 1
		}
		if jsonMode {
			err = writeStandaloneValidationJSON(stdout, "result")
		} else {
			_, err = fmt.Fprintln(stdout, "VALID: structural result only; conforms to schema 1.0; request ID not matched; research not verified")
		}
		if err != nil {
			fmt.Fprintln(stderr, "cannot write result validation result:", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "verify-receipt" {
		jsonMode := len(args) == 5 && args[4] == "--json"
		if len(args) != 4 && !jsonMode {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if err := verifyReceipt(args[1], args[2], args[3]); err != nil {
			fmt.Fprintln(stderr, "INVALID: "+err.Error())
			return 1
		}
		var err error
		if jsonMode {
			err = writePairCheckJSON(stdout, true)
		} else {
			_, err = fmt.Fprintln(stdout, "MATCH: structural receipt matches local inputs; research not verified")
		}
		if err != nil {
			fmt.Fprintln(stderr, "cannot write receipt verification:", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "summary" {
		distinct := len(args) == 4 && args[3] == "--distinct-references"
		jsonMode := len(args) == 4 && args[3] == "--json"
		if len(args) != 3 && !distinct && !jsonMode {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		result, err := loadValidatedPair(args[1], args[2])
		if err != nil {
			fmt.Fprintln(stderr, "INVALID: "+err.Error())
			return 1
		}
		review := result["review"].(map[string]any)
		citations := result["citations"].([]any)
		citationLines := fmt.Sprintf("Supplied citations: %d\n", len(citations))
		if distinct || jsonMode {
			references := make(map[string]struct{})
			for _, citation := range citations {
				references[citation.(map[string]any)["reference"].(string)] = struct{}{}
			}
			if jsonMode {
				record := map[string]any{
					"summary_version": "1.0", "contract_version": contractVersion,
					"structural_validation": "VALID", "research_verified": false,
					"request_id": result["request_id"], "supplied_result_status": result["status"],
					"supplied_citation_rows": len(citations), "distinct_supplied_reference_strings": len(references),
					"supplied_review_disposition_unverified": review["disposition"],
				}
				if err := json.NewEncoder(stdout).Encode(record); err != nil {
					fmt.Fprintln(stderr, "cannot write structural summary:", err)
					return 1
				}
				return 0
			}
			citationLines = fmt.Sprintf("Supplied citation rows: %d\nDistinct supplied reference strings: %d\n", len(citations), len(references))
		}
		if _, err := fmt.Fprintf(stdout, "VALID: structural summary only; research not verified\nRequest ID: %s\nSupplied result status: %s\n%sSupplied review disposition (unverified): %s\n", result["request_id"], result["status"], citationLines, review["disposition"]); err != nil {
			fmt.Fprintln(stderr, "cannot write structural summary:", err)
			return 1
		}
		return 0
	}
	validateJSON := len(args) == 4 && args[0] == "validate" && args[3] == "--json"
	if !validateJSON && (len(args) != 3 || (args[0] != "validate" && args[0] != "receipt")) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if args[0] == "validate" {
		if err := validatePair(args[1], args[2]); err != nil {
			fmt.Fprintln(stderr, "INVALID: "+err.Error())
			return 1
		}
		var err error
		if validateJSON {
			err = writePairCheckJSON(stdout, false)
		} else {
			_, err = fmt.Fprintln(stdout, "VALID: request/result pair conforms to schema 1.0")
		}
		if err != nil {
			fmt.Fprintln(stderr, "cannot write validation result:", err)
			return 1
		}
		return 0
	}
	record := receiptRecord{
		ContractVersion:      contractVersion,
		ReceiptVersion:       "1.0",
		StructuralValidation: "INVALID",
	}
	exit := 0
	if err := fillReceipt(&record, args[1], args[2]); err != nil {
		message := err.Error()
		record.Diagnostic = &message
		exit = 1
	} else {
		record.StructuralValidation = "VALID"
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(record); err != nil {
		fmt.Fprintln(stderr, "cannot write receipt:", err)
		return 1
	}
	return exit
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
