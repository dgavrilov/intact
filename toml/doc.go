// Package toml edits TOML documents without reformatting unrelated content.
//
// The shared rules for paths, edits, comments and errors are described in
// package github.com/dgavrilov/intact.
//
// # Syntax
//
//   - Supports tables, dotted keys, inline tables and arrays of tables. There
//     is no null.
//   - Reads TOML 1.1.0, including line breaks and trailing commas in inline
//     tables, \e, \xHH and times without seconds. Written values use TOML 1.0
//     syntax only; TOML 1.1 syntax stays only where the source has it.
//   - Syntax errors report a one-based line and column. Columns count Unicode
//     code points.
//
// # Values
//
//   - Value returns [LocalDate], [LocalTime] or [LocalDateTime] for values
//     without a time zone, and time.Time for dates with a time zone. Use these
//     types to set local values. Invalid local dates and times return
//     ErrOutOfRange.
//   - LocalTime.Precision 0 writes the fewest fractional digits that keep the
//     nanoseconds, as [LocalTime.String] does. A non-zero precision that drops
//     non-zero digits returns ErrOutOfRange. The written value reads back with
//     the precision of its digits, so a value written with precision 0 over
//     .500 rewrites it as .5.
//   - Set keeps the style of the old value where that style can hold the new
//     one. A multi-line string stays multi-line; a literal string that cannot
//     hold the value becomes a basic one. The line breaks of the value are
//     written as they are. A non-negative integer keeps its 0x, 0o or 0b prefix
//     and the case of hexadecimal digits, but not _ separators. A date-time
//     keeps a space or t as its separator.
//
// # Tables
//
// A table can span non-adjacent regions. A new key in a table that only
// headers define is written as a new [table] section at the end of the
// document. The root foot is the comment block after the last expression; the
// last table has no own foot.
package toml
