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
