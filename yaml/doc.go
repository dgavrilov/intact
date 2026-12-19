// Package yaml edits YAML documents without reformatting unrelated content.
//
// The shared rules for paths, edits, comments and errors are described in
// package github.com/dgavrilov/intact.
//
// # Documents
//
//   - The root is the first document of a stream; later documents are kept.
//     Document.Documents reports their number.
//     In a stream with only comments, the last comment block is the root foot.
//   - Mapping keys must be strings. An alias to a string is a valid key, but
//     its entry cannot be renamed.
//   - Paths through aliases also count towards the limit of 256 keys and
//     indexes. Aliases can add at most 100 000 values or one value per source
//     byte, whichever is greater. Exceeding a limit returns ErrUnsupported.
//   - Syntax errors report a one-based line and column. Columns count Unicode
//     code points.
//
// # Values
//
//   - Plain scalars resolve with the YAML 1.2 core schema: yes and on are
//     strings, and 0755 is the integer 755. ! and !!str make a string. Tags
//     other than the core schema tags and !!timestamp return ErrUnsupported.
//   - Written strings that a YAML 1.1 reader would resolve to another type,
//     such as yes, 0755, 12:30 or 2024-01-02, get double quotes. Written
//     floats always contain a dot.
//   - A written time.Time keeps its UTC offset and gets an explicit timestamp
//     tag; an offset with seconds returns ErrUnsupported, and so does one
//     value that holds the same instant with two different offsets. Untagged
//     timestamps read as strings; !!timestamp values read as DateTime.
//
// # Anchors and merge keys
//
//   - Value edits on or inside an anchored node that an alias references
//     return ErrUnsupported, because they would change the aliased values.
//     Comment edits are allowed.
//   - A merge key << is an ordinary key. The entries it merges are not visible
//     in its mapping, and edits of that mapping do not change them.
package yaml
