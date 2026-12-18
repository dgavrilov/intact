// Package intact edits INI, JSON/JSONC, TOML and YAML documents without
// disturbing the rest of the file.
//
// An edit changes only the bytes of the edited entry. Comments, indentation,
// quoting of other values, key order, line endings (including mixed ones), a
// missing final newline, the encoding and the BOM stay as they are. An edit
// that cannot be made safely returns an error and leaves the document
// unchanged.
//
// This package holds the shared errors, kinds, options and comments. Each
// format has its own package:
//
//   - github.com/dgavrilov/intact/ini
//   - github.com/dgavrilov/intact/jsonc (JSON and JSONC)
//   - github.com/dgavrilov/intact/toml
//   - github.com/dgavrilov/intact/yaml
//
// The library has no file I/O, format detection, query language or automatic
// formatting.
//
// # Documents
//
// Each format package has its own Document and Node types with the same
// methods, so a document of one format cannot be passed where another format
// is expected.
//
//   - Parse(data []byte, opts ...Option) (*Document, error) reads a copy of
//     data; the caller can reuse the buffer. jsonc.ParseStrict also rejects
//     comments and trailing commas, including in later edits.
//   - New(opts ...Option) (*Document, error) creates an empty mapping.
//   - Only Parse and New create a usable document. A zero Document or Node
//     does not panic: reads report [Missing] or false. Methods that return an
//     error, including Bytes and WriteTo, return [ErrInvalidPath] without
//     writing any bytes.
//   - The decoded UTF-8 document, excluding its BOM, is limited to 64 MiB. A
//     path in the document can contain up to 256 keys and array indexes in
//     total. Exceeding either limit returns [ErrUnsupported].
//   - Bytes returns an independent copy in the original encoding. WriteTo
//     writes the same bytes.
//   - Modified compares the current bytes with the original. Bytes and WriteTo
//     do not reset it.
//   - Encoding and HasBOM describe the source.
//
// A document is not safe for concurrent use, including concurrent reads:
// reads can update an internal key index.
//
// # Paths
//
// At(path ...any) selects a node. No arguments select the root. A string is
// one literal key: dots, slashes and stars have no special meaning. A
// non-negative int is a zero-based array index. Node.At extends a path.
//
// A node stores a path, not a value. It resolves against the current document
// on every access. An index is a position, not an item identity: after
// Insert(0, …), At(1) selects the item that was at position 0. Errors show
// literal keys in quotes and indexes as numbers: ["0"] is a key and [0] is an
// index.
//
// # Encodings
//
// [WithEncoding] accepts [Auto] (default), [UTF8], [UTF16LE], [UTF16BE],
// [Windows1251], [Windows1252], [Latin1] (ISO-8859-1), [CP866] and [KOI8R].
// Auto detects a UTF-8 or UTF-16 BOM and otherwise uses UTF-8; specify other
// encodings explicitly. Invalid input, a BOM that conflicts with the requested
// encoding and text that the encoding cannot represent return [ErrEncoding]. A
// BOM is never added.
//
// Single-byte encodings treat leading bytes EF BB BF as text. Windows1252
// rejects the undefined bytes 81, 8D, 8F, 90 and 9D (hex). Latin1 accepts
// every byte, including the control characters at 80–9F.
//
// In a UTF-8 or UTF-16 document without a BOM, an edit whose encoded text
// starts with the bytes of any BOM returns [ErrEncoding], because the result
// would read back as a BOM. Examples are U+FEFF at the start of the text, and
// U+FFFE in UTF-16.
//
// # Transactions
//
// Document.Edit(func(Node) error) applies a batch atomically. Later operations
// see earlier ones. A callback error or any failed mutation, even an ignored
// one, discards the whole batch. A panic propagates and publishes nothing.
// Nested Edit calls and writes through the document during the callback
// return [ErrTransaction]; nodes from the callback expire when it returns.
//
// # Reading
//
//   - Exists and Kind: [Missing] for an unresolved path, [Null] for null.
//   - Value: an independent native value, []any or map[string]any.
//   - AsString, AsInt, AsFloat, AsBool: a strict typed read, with no
//     conversion between kinds.
//   - Decode: a projection through encoding/json and json tags. It cannot
//     represent NaN or infinities ([ErrUnsupported]).
//   - Raw: the original UTF-8 token of the value. A value without a contiguous
//     token returns [ErrUnsupported].
//   - Len: the number of mapping entries or array items.
//   - Members and Elements: an iter.Seq2 over keys or indexes in source order.
//     Do not edit a container while you iterate over it.
//   - Comments: [Comments] with Head, Line and Foot.
//
// # Editing
//
//   - Set(value) replaces a value or adds a missing key to an existing mapping.
//   - Delete removes a key or an array item; a missing key is a no-op.
//   - Rename(name) renames a key; an existing name returns [ErrAlreadyExists].
//   - Insert(index, value) inserts into an array, 0 <= index <= Len().
//   - Append(value) adds to the end of an array.
//   - SetComments replaces all comment fields. SetHeadComment,
//     SetLineComment and SetFootComment replace one field; empty clears it.
//
// Rules:
//
//   - Parents are not created implicitly. Empty parents are not removed. nil
//     means null, not deletion.
//   - Values are strings, booleans, signed and unsigned integers (up to
//     math.MaxInt64), floats, slices, maps with string keys, json.Number and
//     the temporal types of the format. A json.Number becomes int64 when it
//     fits. An integer token outside int64 is kept as is, never rounded
//     through float64. Other tokens become float64 when finite; otherwise the
//     token is kept.
//   - Setting an equal value does nothing. NaN equals NaN; 0.0 and -0.0
//     differ. Two times are equal only with the same instant and the same UTC
//     offset.
//   - In TOML (root) and INI (section), setting a whole mapping edits only the
//     differing members.
//   - New text follows the local layout: indentation, delimiter spacing and
//     line endings of nearby entries. An empty multi-line container takes the
//     indentation step of the document.
//   - A changed string keeps its quote style when that style can hold the new
//     text. Otherwise the basic quoted form of the format is used, for example
//     a TOML literal string with ' becomes a basic string.
//
// # Verification
//
// Every edit is parsed again and checked before it is published. A failed
// check returns [ErrUnsupported] and changes nothing.
//
//   - The whole new tree equals the old tree with the requested change.
//   - Bytes outside the edited entry are unchanged. An insertion or a new key
//     may change only the gap between two neighbouring entries; a deletion
//     only the span from the previous value to the next entry. When a format
//     cannot give an entry one contiguous span (for example a TOML table split
//     by another table), the check uses the span of its parent; for the root
//     that is the whole document.
//   - Siblings keep their comments and the object keeps its key order. A
//     sibling may gain a comment that had no owner before, for example after
//     its neighbour is deleted.
//
// # Comments
//
// Comment text is returned and accepted without markers (#, ;, //, /* */).
// Existing markers and padding are kept when a comment changes.
// SetLineComment("") and SetComments with an empty Line also remove a
// same-line marker without text, such as "x = 1 #"; other comment edits keep
// it.
//
//   - A same-line comment and the contiguous block directly above an entry
//     belong to that entry.
//   - A blank line breaks ownership. Detached and ambiguous comments are kept.
//   - Trailing comments inside a container belong to the container (its foot).
//   - Deleting an entry deletes its own comments.
//   - A placement that the format cannot represent returns [ErrUnsupported].
//     Only changed fields are checked, so an existing multi-line block comment
//     does not block other comment edits.
//
// # Errors
//
// Every error matches one of the Err sentinels through errors.Is. The message
// includes the operation and path, or the parser location for syntax errors.
// Two kinds of errors are passed through as they are: an error from the
// io.Writer of WriteTo and an error that the Edit callback returns. Parse
// keeps the class a format package reports: a valid document that the package
// cannot represent returns [ErrUnsupported], not [ErrSyntax].
package intact
