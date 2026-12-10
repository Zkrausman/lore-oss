# Lore OSS

<p align="center">
  <img src="assets/lore-logo.png" alt="Open book inside a magnifying glass" width="240">
</p>

A small, local Go CLI for checking manually supplied request and result JSON, and comparing saved structural receipts. It does not run prompts, fetch sources, or verify factual claims.

> **Status:** Development project (artifact contract schema 1.0; no versioned release yet). Public issue and PR review is best effort, with no response-time, long-term support, or release-cadence commitment. See the [maintenance and synchronization policy](https://github.com/Zkrausman/lore-oss/wiki/Development), [releases](https://github.com/Zkrausman/lore-oss/releases), and [tags](https://github.com/Zkrausman/lore-oss/tags).

## Build and test

Go 1.22 or newer is required. The CLI uses the Go standard library only.

```sh
cd tools/offline-artifact-contract/go-cli
GOTOOLCHAIN=local GOPROXY=off go test ./...
GOTOOLCHAIN=local GOPROXY=off go build -trimpath -o lore-artifact .
```

## Try it

From `tools/offline-artifact-contract/go-cli`:

```sh
./lore-artifact --help
./lore-artifact validate-request ../fixtures/request.json
./lore-artifact validate ../fixtures/request.json ../fixtures/result.json
```

A `VALID` result means the supplied JSON has the expected structure. It does not establish truth, source authenticity, citation support, research completion, or review acceptance. The included examples are fictional.

## Documentation

- [Getting started](https://github.com/Zkrausman/lore-oss/wiki/Getting-Started)
- [CLI reference](https://github.com/Zkrausman/lore-oss/wiki/CLI-Reference)
- [Design and scope](https://github.com/Zkrausman/lore-oss/wiki/Design-and-Scope)
- [Development and contributions](https://github.com/Zkrausman/lore-oss/wiki/Development)

Each command's `--help` output is the local reference. The wiki explains common workflows and the boundaries of each result.
