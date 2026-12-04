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

The included example files are fictional. Structural validation does not establish evidence authenticity or acceptance.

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

Try a mismatched fictional result:

```sh
./lore-artifact validate ../fixtures/request.json ../fixtures/id-mismatch.json
```

This prints `INVALID: result.request_id: does not match request.request_id`
to standard error and exits with status 1. Status 0 means success, 1 means
invalid input or an I/O failure, and 2 means incorrect command usage.
