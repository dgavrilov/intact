// Package ini edits INI documents without reformatting unrelated content.
//
// The shared rules for paths, edits, comments and errors are described in
// package github.com/dgavrilov/intact.
//
// # Syntax
//
//   - Section names and values are literal strings: no number conversion,
//     interpolation or backslash continuation. A backslash is a literal
//     character. Values occupy one line.
//   - Keys use = or :. A ; or # after whitespace starts an inline comment;
//     directly after the delimiter it is data. A comment can follow a closing
//     ] without a space.
//   - As in Windows profile files, a value in matching single or double
//     quotes loses only the outer pair; quotes inside are literal. The closing
//     quote is the first one followed only by blanks or by blanks and a
//     comment. Without such a quote, the value is bare: "a" b reads as is.
//   - A repeated key in a section or at the root is read as its last
//     occurrence. Delete removes every occurrence; other edits of the key
//     return ErrUnsupported, as does Set of its section.
//   - Names are case-sensitive: [A] and [a] are different sections. Repeated
//     sections and a root key with the same name as a section are syntax
//     errors.
//   - Syntax errors report a one-based line and column. Columns count Unicode
//     code points.
//
// # Paths
//
// Root keys before the first section are addressed directly: At("key").
// Sections: At("section", "key"). Add an empty section with
// At("name").Set(map[string]string{}).
//
// # Layout
//
// A key in a container without keys and the keys of a new section copy the
// delimiter of the nearest key in the document. The indentation is copied
// only between sections. A new section gets a blank line before it when a
// blank line separates the last section from the entry above it. The first
// root key goes below a file header separated by a blank line.
//
// # Comments
//
//   - A comment block immediately above a section header belongs to that
//     header. A block after the last key belongs to its section if a blank
//     line or the end of the file follows it. A new foot before a header gets
//     a blank line after it.
//   - The root foot follows the last root key; with sections and no root keys
//     there is no root foot.
//   - Deleting a section keeps detached comments between its keys and after
//     the section.
//   - Spaces and tabs around comment text are preserved when the text changes
//     and are not part of the returned text.
package ini
