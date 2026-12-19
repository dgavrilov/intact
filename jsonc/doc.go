// Package jsonc edits JSON and JSONC documents without reformatting unrelated
// content. JSONC adds comments and trailing commas; ParseStrict rejects both.
//
// The shared rules for paths, edits, comments and errors are described in
// package github.com/dgavrilov/intact.
//
// # Values
//
//   - A repeated key is read as its last occurrence, like encoding/json does.
//     Delete removes every occurrence; other edits of the key or below it
//     return ErrUnsupported, as does Set of a value that holds one.
//   - Unpaired Unicode surrogates in strings or keys are syntax errors. Error
//     positions count lines and Unicode code points starting at one.
//   - An integer outside int64 and a number outside float64 keep their token:
//     Kind stays Integer or Float, AsInt and AsFloat return ErrOutOfRange and
//     Value returns json.Number. Setting that json.Number back changes nothing.
//   - Set and Insert reject invalid json.Number tokens with ErrTypeMismatch.
//
// # Layout
//
// A new non-empty array or object gets one line per member in a parent that
// spans several lines, and stays on one line in a one-line parent. A replaced
// array or object keeps its own choice. On one line, the blanks after : and ,
// follow the nearby members.
//
// # Comments
//
//   - A new root foot goes after the root value at the end of the document; a
//     nested container gets it before its closing bracket. A scalar inside a
//     container cannot get a new foot, because a comment below it reads as the
//     head of the next sibling.
//   - A block comment between a comma and the next member is ambiguous: it
//     stays when a neighbour is deleted.
//   - A new member goes after the same-line block comment of the previous
//     member, so that comment keeps its owner. If another comment would become
//     the line comment of the new member, the insertion returns
//     ErrUnsupported. A new head for a sibling on the same line starts a new
//     line after the comma.
//   - An array insertion in front of an element with a head comment on the
//     same line, as in [ /* h */ 1 ], returns ErrUnsupported: after the new
//     comma the comment would have no owner.
package jsonc
