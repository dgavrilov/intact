# intact

Edit INI, JSON/JSONC, TOML and YAML documents in Go without disturbing the rest of the file.

An edit changes only the bytes of the edited entry. Comments, indentation, quoting of other values,
key order, line endings (including mixed ones), a missing final newline, the encoding and the BOM
stay as they are. An edit that cannot be made safely returns an error and leaves the document
unchanged.

```sh
go get github.com/dgavrilov/intact
```

Requires Go 1.24 or later. No external dependencies.

| Package                             | Format                                     |
| ----------------------------------- | ------------------------------------------ |
| `github.com/dgavrilov/intact/ini`   | INI                                        |
| `github.com/dgavrilov/intact/jsonc` | JSON and JSONC (comments, trailing commas) |
| `github.com/dgavrilov/intact/toml`  | TOML                                       |
| `github.com/dgavrilov/intact/yaml`  | YAML                                       |
| `github.com/dgavrilov/intact`       | shared errors, kinds, options, comments    |

The library has no file I/O, format detection, query language or automatic formatting.

## Example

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

## Documents

Each format package has its own `Document` and `Node` types with the same methods, so a document of
one format cannot be passed where another format is expected:

- `Parse(data []byte, opts ...intact.Option) (*Document, error)` reads a copy of `data`; the caller
  can reuse the buffer. `jsonc.ParseStrict` also rejects comments and trailing commas, including in
  later edits.
- `New(opts ...intact.Option) (*Document, error)` creates an empty mapping.
- Only `Parse` and `New` create a usable document. A zero `Document` or `Node` does not panic: reads
  report `Missing` or `false`. Methods that return an error, including `Bytes` and `WriteTo`, return
  `ErrInvalidPath` without writing any bytes.
- The decoded UTF-8 document, excluding its BOM, is limited to 64 MiB. A path in the document can
  contain up to 256 keys and array indexes in total. Exceeding either limit returns
  `ErrUnsupported`.
- `Bytes() ([]byte, error)` returns an independent copy in the original encoding.
  `WriteTo(io.Writer) (int64, error)` writes the same bytes.
- `Modified() bool` compares the current bytes with the original. `Bytes` and `WriteTo` do not reset
  it.
- `Encoding() intact.Encoding` and `HasBOM() bool` describe the source.

A document is not safe for concurrent use, including concurrent reads: reads can update an internal
key index.

### Paths

`At(path ...any) Node` selects a node. No arguments select the root. A `string` is one literal key:
dots, slashes and stars have no special meaning. A non-negative `int` is a zero-based array index.
`Node.At` extends a path.

A node stores a path, not a value. It resolves against the current document on every access. An
index is a position, not an item identity: after `Insert(0, …)`, `At(1)` selects the item that was
at position 0. Errors show literal keys in quotes and indexes as numbers: `["0"]` is a key and `[0]`
is an index.

### Encodings

`intact.WithEncoding` accepts `Auto` (default), `UTF8`, `UTF16LE`, `UTF16BE`, `Windows1251`,
`Windows1252`, `Latin1` (ISO-8859-1), `CP866` and `KOI8R`. `Auto` detects a UTF-8 or UTF-16 BOM and
otherwise uses UTF-8; specify other encodings explicitly. Invalid input, a BOM that conflicts with
the requested encoding and text that the encoding cannot represent return `ErrEncoding`. A BOM is
never added. Single-byte encodings treat leading bytes `EF BB BF` as text. `Windows1252` rejects
undefined bytes `81`, `8D`, `8F`, `90` and `9D` (hex). `Latin1` accepts every byte, including the
control characters at `80`–`9F`. In a UTF-8 or UTF-16 document without a BOM, an edit that puts
U+FEFF at the start of the text returns `ErrEncoding`, because the result would read back as a BOM.

### Transactions

`Edit(func(Node) error) error` applies a batch atomically. Later operations see earlier ones. A
callback error or any failed mutation, even an ignored one, discards the whole batch. A panic
propagates and publishes nothing. Nested `Edit` calls and writes through the document during the
callback return `ErrTransaction`; nodes from the callback expire when it returns.

## Reading

| Method                                   | Result                                                |
| ---------------------------------------- | ----------------------------------------------------- |
| `Exists() bool`, `Kind() intact.Kind`    | `Missing` for an unresolved path, `Null` for null     |
| `Value() (any, error)`                   | independent native value, `[]any` or `map[string]any` |
| `AsString`, `AsInt`, `AsFloat`, `AsBool` | strict typed read, no conversion between kinds        |
| `Decode(dst any) error`                  | projection through `encoding/json` and `json` tags    |
| `Raw() ([]byte, error)`                  | original UTF-8 token of the value                     |
| `Len() (int, error)`                     | number of mapping entries or array items              |
| `Members()`, `Elements()`                | `iter.Seq2` over keys or indexes in source order      |
| `Comments() (intact.Comments, error)`    | `Head []string`, `Line string`, `Foot []string`       |

Kinds: `Missing`, `Null`, `Bool`, `Integer`, `Float`, `String`, `Array`, `Object`, `Date`, `Time`,
`DateTime`. Do not edit a container while you iterate over it. `Decode` cannot represent NaN or
infinities (`ErrUnsupported`). `Raw` returns `ErrUnsupported` for a value without a contiguous
token.

## Editing

| Method                                               | Effect                                                      |
| ---------------------------------------------------- | ----------------------------------------------------------- |
| `Set(value any)`                                     | replace a value or add a missing key to an existing mapping |
| `Delete()`                                           | remove a key or an array item; a missing key is a no-op     |
| `Rename(name string)`                                | rename a key; an existing name returns `ErrAlreadyExists`   |
| `Insert(index int, value any)`                       | insert into an array, `0 <= index <= Len()`                 |
| `Append(value any)`                                  | add to the end of an array                                  |
| `SetComments(intact.Comments)`                       | replace all comment fields                                  |
| `SetHeadComment`, `SetLineComment`, `SetFootComment` | replace one field; empty clears it                          |

Rules:

- Parents are not created implicitly. Empty parents are not removed. `nil` means null, not deletion.
- Values: strings, booleans, signed and unsigned integers (up to `math.MaxInt64`), floats, slices,
  maps with string keys, `json.Number` and the format's temporal types. A `json.Number` becomes
  `int64` when it fits. An integer token outside `int64` is kept as is, never rounded through
  `float64`. Other tokens become `float64` when finite; otherwise the token is kept.
- Setting an equal value does nothing. NaN equals NaN; `0.0` and `-0.0` differ. Two times are equal
  only with the same instant and the same UTC offset.
- In TOML (root) and INI (section), setting a whole mapping edits only the differing members.
- New text follows the local layout: indentation, delimiter spacing and line endings of nearby
  entries. An empty multi-line container takes the indentation step of the document.
- A changed string keeps its quote style when that style can hold the new text. Otherwise the
  format's basic quoted form is used, for example a TOML literal string with `'` becomes a basic
  string.

### Verification

Every edit is parsed again and checked before it is published. A failed check returns
`ErrUnsupported` and changes nothing.

- The whole new tree equals the old tree with the requested change.
- Bytes outside the edited entry are unchanged. An insertion or a new key may change only the gap
  between two neighbouring entries; a deletion only the span from the previous value to the next
  entry. When a format cannot give an entry one contiguous span (for example a TOML table split by
  another table), the check uses the span of its parent; for the root that is the whole document.
- Siblings keep their comments and the object keeps its key order. A sibling may gain a comment that
  had no owner before, for example after its neighbour is deleted.

### Comments

Comment text is returned and accepted without markers (`#`, `;`, `//`, `/* */`). Existing markers
and padding are kept when a comment changes. `SetLineComment("")` and `SetComments` with an empty
`Line` also remove a same-line marker without text, such as `x = 1 #`; other comment edits keep it.

- A same-line comment and the contiguous block directly above an entry belong to that entry.
- A blank line breaks ownership. Detached and ambiguous comments are kept.
- Trailing comments inside a container belong to the container (its foot).
- Deleting an entry deletes its own comments.
- A placement that the format cannot represent returns `ErrUnsupported`. Only changed fields are
  checked, so an existing multi-line block comment does not block other comment edits.

## Errors

Every error matches one of these sentinels through `errors.Is`. The message includes the operation
and path, or the parser location for syntax errors:

| Error              | Meaning                                                       |
| ------------------ | ------------------------------------------------------------- |
| `ErrNotFound`      | the path or its parent does not exist                         |
| `ErrInvalidPath`   | a path step is not a `string` or `int`, or the key is invalid |
| `ErrTypeMismatch`  | wrong kind for the operation or the typed read                |
| `ErrOutOfRange`    | index, number, date or time out of range                      |
| `ErrAlreadyExists` | rename target exists                                          |
| `ErrUnsupported`   | the edit cannot be made without changing other content        |
| `ErrEncoding`      | invalid or unrepresentable text                               |
| `ErrSyntax`        | the input does not parse                                      |
| `ErrTransaction`   | invalid use of `Edit` or an expired node                      |

Two kinds of errors are passed through as they are: an error from the `io.Writer` of `WriteTo` and
an error that the `Edit` callback returns. `Parse` keeps the class a format package reports: a valid
document that the package cannot represent returns `ErrUnsupported`, not `ErrSyntax`.

## Format notes

### INI

- The decoded UTF-8 document is limited to 64 MiB. Larger documents return `ErrUnsupported`. Syntax
  errors report a one-based line and column. Columns count Unicode code points.
- Section names and values are literal strings: no number conversion, interpolation or backslash
  continuation. A backslash is a literal character. Values occupy one line.
- Keys use `=` or `:`. `;` or `#` after whitespace starts an inline comment; directly after the
  delimiter it is data. A comment can follow a closing quote or `]` without a space. Double the
  matching quote to escape it inside a quoted value.
- Root keys before the first section are addressed directly: `At("key")`. Sections:
  `At("section", "key")`. Add an empty section with `At("name").Set(map[string]string{})`.
- Names are case-sensitive: `[A]` and `[a]` are different sections. Duplicate keys or sections and a
  root key with the same name as a section are syntax errors.
- A key in a container without keys and the keys of a new section copy the delimiter of the nearest
  key in the document. The indentation is copied only between sections. A new section gets a blank
  line before it when a blank line separates the last section from the entry above it.
- A comment block immediately above a section header belongs to that header. A block after the last
  key belongs to its section if a blank line or the end of the file follows it. A new foot before a
  header gets a blank line after it. The root foot follows the last root key; with sections and no
  root keys there is no root foot.
- Deleting a section keeps detached comments between its keys and after the section. The first root
  key goes below a file header separated by a blank line. Spaces and tabs around comment text are
  preserved when the text changes and are not part of the returned text.

### JSON and JSONC

- The decoded UTF-8 document is limited to 64 MiB. Paths support up to 256 keys and array indexes in
  total. Exceeding either limit returns `ErrUnsupported`.
- Unpaired Unicode surrogates in strings or keys are syntax errors. Error positions count lines and
  Unicode code points starting at one.
- `Set` and `Insert` reject invalid `json.Number` tokens with `ErrTypeMismatch`.
- A new non-empty array or object gets one line per member in a parent that spans several lines, and
  stays on one line in a one-line parent. A replaced array or object keeps its own choice. On one
  line, the blanks after `:` and `,` follow the nearby members.
- Duplicate keys are syntax errors. An integer outside `int64` and a number outside `float64` keep
  their token: `Kind` stays `Integer` or `Float`, `AsInt`/`AsFloat` return `ErrOutOfRange` and
  `Value` returns `json.Number`. Setting that `json.Number` back changes nothing.
- A new root foot goes after the root value at the end of the document; a nested container gets it
  before its closing bracket. A scalar inside a container cannot get a new foot, because a comment
  below it reads as the head of the next sibling.
- A block comment between a comma and the next member is ambiguous: it stays when a neighbour is
  deleted.
- A new member goes after the previous member's same-line block comment, so that comment keeps its
  owner. If another comment would become the line comment of the new member, the insertion returns
  `ErrUnsupported`. A new head for a sibling on the same line starts a new line after the comma.
- An array insertion in front of an element with a head comment on the same line, as in
  `[ /* h */ 1 ]`, returns `ErrUnsupported`: after the new comma the comment would have no owner.

### TOML

- Supports tables, dotted keys, inline tables and arrays of tables. There is no null.
- Reads TOML 1.1.0, including line breaks and trailing commas in inline tables, `\e`, `\xHH` and
  times without seconds. Written values use TOML 1.0 syntax only; TOML 1.1 syntax stays only where
  the source has it.
- `Set` keeps the style of the old value where that style can hold the new one. A multi-line string
  stays multi-line; a literal string that cannot hold the value becomes a basic one. The line breaks
  of the value are written as they are. A non-negative integer keeps its `0x`, `0o` or `0b` prefix
  and the case of hexadecimal digits, but not `_` separators. A date-time keeps a space or `t` as
  its separator.
- The decoded UTF-8 document is limited to 64 MiB. A path can contain at most 256 keys and array
  indexes in total. Exceeding either limit returns `ErrUnsupported`.
- Syntax errors report a one-based line and column. Columns count Unicode code points.
- `Value` returns `toml.LocalDate`, `toml.LocalTime` or `toml.LocalDateTime` for values without a
  time zone, and `time.Time` for dates with a time zone. Use the types from
  `github.com/dgavrilov/intact/toml` instead of `go-toml/v2` when setting or inspecting local
  values.
- A table can span non-adjacent regions. A new key in a table that only headers define is written as
  a new `[table]` section at the end of the document.
- The root foot is the comment block after the last expression; the last table has no own foot.
- Invalid local dates and times return `ErrOutOfRange`.
- `LocalTime.Precision` 0 writes the fewest fractional digits that keep the nanoseconds, as
  `LocalTime.String` does. A non-zero precision that drops non-zero digits returns `ErrOutOfRange`.
  The written value reads back with the precision of its digits, so a value written with precision 0
  over `.500` rewrites it as `.5`.

### YAML

- The root is the first document of a stream; later documents are kept. Mapping keys must be
  strings. An alias to a string is a valid key, but its entry cannot be renamed.
- The decoded UTF-8 document is limited to 64 MiB. A path can contain at most 256 keys and array
  indexes in total, also through aliases. Aliases can add at most 100 000 values or one value per
  source byte, whichever is greater. Exceeding a limit returns `ErrUnsupported`.
- Syntax errors report a one-based line and column. Columns count Unicode code points.
- Plain scalars resolve with the YAML 1.2 core schema: `yes` and `on` are strings, and `0755` is the
  integer 755. `!` and `!!str` make a string. Tags other than the core schema tags and `!!timestamp`
  return `ErrUnsupported`.
- Written strings that a YAML 1.1 reader would resolve to another type, such as `yes`, `0755`,
  `12:30` or `2024-01-02`, get double quotes. Written floats always contain a dot.
- A merge key `<<` is an ordinary key. The entries it merges are not visible in its mapping, and
  edits of that mapping do not change them.
- Value edits on or inside an anchored node that an alias references return `ErrUnsupported`,
  because they would change the aliased values. Comment edits are allowed.
- A written `time.Time` keeps its UTC offset and gets an explicit timestamp tag; an offset with
  seconds returns `ErrUnsupported`, and so does one value that holds the same instant with two
  different offsets. Untagged timestamps read as strings; `!!timestamp` values read as `DateTime`.
- In a stream with only comments, the last comment block is the root foot.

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
a value to itself changes nothing, and that a failed edit leaves the bytes unchanged.
