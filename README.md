# intact

[![Go Reference](https://pkg.go.dev/badge/github.com/dgavrilov/intact.svg)](https://pkg.go.dev/github.com/dgavrilov/intact)
[![Go version](https://img.shields.io/badge/go-%3E%3D1.24-00ADD8?logo=go)](go.mod)

Edit INI, JSON/JSONC, TOML and YAML documents in Go without disturbing the rest of the file.

Most encoders rewrite the whole file: comments disappear, keys get sorted, quotes and indentation
change. intact changes only the bytes of the edited entry, so a program can update a user's
configuration file and leave the rest exactly as the user wrote it.

## Features

- **Byte-exact edits.** Comments, indentation, quoting of other values, key order, line endings
  (including mixed ones), a missing final newline, the encoding and the BOM stay as they are.
- **Safe by default.** Every edit is parsed again and checked before it is published. An edit that
  cannot be made safely returns an error and leaves the document unchanged.
- **Comments as data.** Read and write the comment above an entry, on its line and after it.
- **Atomic batches.** `Edit` applies several changes together or none of them.
- **New text fits in.** New entries copy the indentation, delimiters and line endings of nearby
  entries; a changed value keeps its quote style where it can.
- **Encodings.** UTF-8, UTF-16 with or without a BOM, Windows-1251, Windows-1252, Latin-1, CP866 and
  KOI8-R.
- **No dependencies.** Only the Go standard library.

## Installation

```sh
go get github.com/dgavrilov/intact
```

Requires Go 1.24 or later.

## Usage

```go
src := []byte("# Server settings\n[server]\nport = 8080 # default\nhost = 'localhost'\n")

doc, err := toml.Parse(src)
if err != nil {
	return err
}

port, _ := doc.At("server", "port").AsInt() // 8080

err = doc.Edit(func(root toml.Node) error {
	if err := root.At("server", "port").Set(9090); err != nil {
		return err
	}
	return root.At("server", "debug").Set(true)
})
if err != nil {
	return err
}

err = doc.At("missing", "key").Set(1) // errors.Is(err, intact.ErrNotFound)

out, _ := doc.Bytes()
// # Server settings
// [server]
// port = 9090 # default
// host = 'localhost'
// debug = true
```

Comments and the layout of a JSONC file, such as a VS Code `settings.json`:

```go
src := []byte(`{
  // Editor
  "editor.fontSize": 14,
  "files.exclude": {
    "**/.svn": true,
  },
}
`)

doc, err := jsonc.Parse(src)
if err != nil {
	return err
}

c, _ := doc.At("editor.fontSize").Comments() // c.Head == []string{"Editor"}

err = doc.Edit(func(root jsonc.Node) error {
	size := root.At("editor.fontSize")
	if err := size.Set(16); err != nil {
		return err
	}
	if err := size.SetLineComment("was 14"); err != nil {
		return err
	}
	return root.At("files.exclude", "**/.git").Set(true)
})

out, _ := doc.Bytes()
// {
//   // Editor
//   "editor.fontSize": 16, // was 14
//   "files.exclude": {
//     "**/.svn": true,
//     "**/.git": true,
//   },
// }
```

A path is a list of literal keys and zero-based array indexes: `At("files.exclude", "**/.git")`
selects the key `**/.git` inside the key `files.exclude`. Dots and stars have no special meaning.

## Packages

| Package                                                                | Format                                     |
| ---------------------------------------------------------------------- | ------------------------------------------ |
| [`intact/ini`](https://pkg.go.dev/github.com/dgavrilov/intact/ini)     | INI                                        |
| [`intact/jsonc`](https://pkg.go.dev/github.com/dgavrilov/intact/jsonc) | JSON and JSONC (comments, trailing commas) |
| [`intact/toml`](https://pkg.go.dev/github.com/dgavrilov/intact/toml)   | TOML 1.0, reads 1.1                        |
| [`intact/yaml`](https://pkg.go.dev/github.com/dgavrilov/intact/yaml)   | YAML 1.2, first document of a stream       |
| [`intact`](https://pkg.go.dev/github.com/dgavrilov/intact)             | shared errors, kinds, options, comments    |

Each format package has its own `Document` and `Node` types with the same methods. The
[package documentation](https://pkg.go.dev/github.com/dgavrilov/intact) describes paths, edits,
comments, verification and errors; each format package describes its own syntax and layout rules.

## Limitations

- No file I/O, format detection, query language or automatic formatting.
- A document is limited to 64 MiB of UTF-8 text and paths to 256 keys and indexes.
- A document is not safe for concurrent use, including concurrent reads.
- Parents are not created implicitly: set a whole mapping to create a new table or section.
- A repeated key in INI or JSON reads as its last occurrence and can only be deleted.

## Benchmarks

A document with 256 keys (about 7.5 KB), each with a comment above it and a comment on its line.
`Set` changes one value; `Edit ×4` changes four values in one batch. Every edit parses the result
again and verifies it, so an edit costs about two parses.

| Format | Parse           | Set             | Edit ×4          |
| ------ | --------------- | --------------- | ---------------- |
| INI    | 44 µs, 125 KiB  | 79 µs, 144 KiB  | 328 µs, 577 KiB  |
| JSONC  | 72 µs, 97 KiB   | 150 µs, 124 KiB | 608 µs, 498 KiB  |
| TOML   | 68 µs, 140 KiB  | 138 µs, 160 KiB | 559 µs, 638 KiB  |
| YAML   | 301 µs, 196 KiB | 411 µs, 216 KiB | 1648 µs, 862 KiB |

Median of six runs, time and memory per operation. Go 1.27.5, Windows, AMD Ryzen 7 8700F. Run them
with:

```sh
go test -run '^$' -bench 'BenchmarkDocument/keys=256' -benchmem .
```

## Development

```sh
task lint      # golangci-lint run ./...
task test      # go test ./...
task coverage  # tests with a coverage report
task fmt       # go fmt and oxfmt
```

The `api.go` file of each format package is generated from `internal/facade`. After a change there,
run `go generate ./...`; a test fails while a generated file is out of date.

Tests compare exact bytes, not only decoded values. Cover no-ops, malformed input, missing parents,
comments, array boundaries, failed batches, buffer ownership and encoding round trips, and parse
every edited document again.

`go test ./...` runs the seed corpus of the fuzz tests. Fuzz one format for longer before a release:

```sh
go test -run '^$' -fuzz '^FuzzYAML$' -fuzztime 5m .   # also FuzzINI, FuzzJSONC, FuzzTOML
```

The fuzz tests check that parsing does not panic, that unedited bytes equal the input, that setting
a value to itself changes nothing, that a failed edit leaves the bytes unchanged, and that a new
string value parses again and reads back.

## Third-party code

The format parsers are modified subsets of other projects. Each directory keeps the license of its
source:

| Directory               | Source                                     | License    |
| ----------------------- | ------------------------------------------ | ---------- |
| `jsonc/internal/parser` | `github.com/tailscale/hujson` cb690bbf4833 | BSD-3      |
| `toml/internal/parser`  | `github.com/pelletier/go-toml/v2` v2.4.3   | MIT        |
| `yaml/internal/parser`  | `go.yaml.in/yaml/v4` v4.0.0                | Apache-2.0 |

`toml/scalar.go`, `toml/time.go` and `toml/time_parse.go` also adapt code from `go-toml/v2` under
the MIT license.

## License

BSD 3-Clause. See [LICENSE](LICENSE).
