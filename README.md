# Lore

A local, offline Go command-line utility for checking the structure of manually supplied JSON documents and comparing saved structural receipts. It does not execute prompts, contact external sources, launch other processes, or certify the truth of supplied content.

## Build and test

Go 1.22 or newer is required. The CLI uses only the standard library.

```sh
cd tools/offline-artifact-contract/go-cli
go test ./...
go build -trimpath -o lore-artifact .
./lore-artifact --help
```

Global `--help` lists all supported command forms and optional output modes.
The included example files are fictional. Structural validation does not establish evidence authenticity or acceptance.

## Artifact schema reference

Use `./lore-artifact schema` (or `./lore-artifact schema --help`) from the
build directory for required request/result fields, ID and text constraints,
allowed status and review values, and citation requirements. This reference
is local help; it reads no input files or sources.

To export the same static field reference as a descriptive JSON object:

```sh
./lore-artifact schema --json
```

This is human reference data, not an executable JSON Schema or a validation
result. It reads no artifact inputs, and the plain `schema` help is unchanged.

## Try it with the fictional examples

Run these commands from the Go CLI directory used above:

```sh
./lore-artifact validate-request --help
./lore-artifact validate-request ../fixtures/request.json
./lore-artifact validate ../fixtures/request.json ../fixtures/result.json
```

Successful validation prints `VALID`; it checks the shape of supplied documents,
not their factual accuracy. Every listed command accepts `-h` or `--help` as
its sole argument to display its own usage and details. If a request filename literally matches a help flag,
supply its explicit path (for example, `./--help`).

Check a result independently when its request is not available:

```sh
./lore-artifact validate-result ../fixtures/result.json
```

```text
VALID: structural result only; conforms to schema 1.0; request ID not matched; research not verified
```

This validates the result's required fields and its ID format but does not
compare the ID to any request. Use `validate REQUEST.json RESULT.json` for
the matching-pair check.

For a local standalone structural success record instead of text, append the
optional `--json` flag to either single-document check:

```sh
./lore-artifact validate-request ../fixtures/request.json --json
./lore-artifact validate-result ../fixtures/result.json --json
```

It returns only `contract_version`, `document_kind` (request or result),
`structural_validation`, `research_verified: false`, and
`request_result_pair_checked: false`. No prompt, result content, citation,
path or ID is included on success. On invalid input, the same existing
diagnostic is printed to standard error with exit 1, and no JSON is produced.

Inspect a valid pair without displaying the prompt, result prose, citation
titles or references, or review note:

```sh
./lore-artifact summary ../fixtures/request.json ../fixtures/result.json
```

```text
VALID: structural summary only; research not verified
Request ID: fiction-001
Supplied result status: complete
Supplied citations: 1
Supplied review disposition (unverified): pending
```

Schema 1.0 does not represent separate sections or claims as structured
arrays, so the command does not infer or count them. Result status is the supplied complete, incomplete or unavailable classification,
not a verification of completion. Citation counts are supplied entries, not
verified sources; the review disposition is supplied metadata, not evidence of
acceptance. Invalid pairs print the same diagnostic
as `validate` and return status 1 without a summary.

For repeated citation references, append the optional flag:

```sh
./lore-artifact summary ../fixtures/request.json ../fixtures/result.json --distinct-references
```

This displays `Supplied citation rows: 1` and `Distinct supplied reference
strings: 1` separately instead of the single default citation count. Distinct
references are counted by exact decoded string equality, without trimming,
normalizing, dereferencing or treating different strings as different verified
sources. Neither count establishes citation authenticity, claim support or
acceptance. The default output and validation rules remain unchanged.

For a local structured summary instead of text, use the mutually exclusive
`--json` option:

```sh
./lore-artifact summary ../fixtures/request.json ../fixtures/result.json --json
```

The JSON object includes `summary_version`, `contract_version`,
`structural_validation`, `research_verified`, `request_id`,
`supplied_result_status`, `supplied_citation_rows`,
`distinct_supplied_reference_strings`, and
`supplied_review_disposition_unverified`. The two count fields have the same
meaning as the distinct-reference text mode. A structurally valid summary
always has `research_verified: false`; it contains no source prose or
reference strings. Invalid pairs produce the usual diagnostic and no JSON
summary. The existing receipt command separately records exact input hashes.

Create and compare a structural receipt:

```sh
receipt_path=$(mktemp)
./lore-artifact receipt ../fixtures/request.json ../fixtures/result.json > "$receipt_path"
./lore-artifact verify-receipt "$receipt_path" ../fixtures/request.json ../fixtures/result.json
```

The final command prints:

```text
MATCH: structural receipt matches local inputs; research not verified
```

The shell redirection writes the JSON receipt locally. The CLI does not
modify the supplied documents. The receipt records their exact byte hashes
and the supplied, unverified review disposition.

For local success metadata rather than text, either pair validation or saved
receipt comparison also accepts a trailing `--json`:

```sh
./lore-artifact validate ../fixtures/request.json ../fixtures/result.json --json
./lore-artifact verify-receipt "$receipt_path" ../fixtures/request.json ../fixtures/result.json --json
```

Both successful objects include `contract_version`, `check_kind`,
`structural_validation`, `request_result_pair_checked: true`, and
`research_verified: false`. Pair validation sets `check_kind` to
`request_result_pair`; a matching saved receipt sets it to
`local_receipt_comparison` and adds `local_receipt_match: true`.
No IDs, hashes, paths, content or diagnostics are included on success. Local
receipt matching is not proof of provenance or authenticity. Invalid inputs
retain the usual diagnostic and exit status, without a JSON success record.

Try a mismatched fictional result:

```sh
./lore-artifact validate ../fixtures/request.json ../fixtures/id-mismatch.json
```

This prints `INVALID: result.request_id: does not match request.request_id`
to standard error and exits with status 1. Status 0 means success, 1 means
invalid input or an I/O failure, and 2 means incorrect command usage.
