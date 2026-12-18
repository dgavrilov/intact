// Adapted from go.yaml.in/yaml/v4 v4.0.0.
// Modified for intact: event parser subset with byte offsets and comment spans.
// From internal/libyaml/node.go
// Copyright 2011-2019 Canonical Ltd
// Copyright 2025 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0
//
// From internal/libyaml/options.go
// Copyright 2025 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0
//
// From internal/libyaml/plugin_parser.go
// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0
//
// From internal/libyaml/yaml.go
// Copyright 2006-2010 Kirill Simonov
// Copyright 2011-2019 Canonical Ltd
// Copyright 2025 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0 AND MIT

package parser

import "fmt"

// Style represents the formatting style of a YAML Node (see [Node.Style])
type Style uint32

// DepthKind represents the type of nesting (flow or block).
type DepthKind string

// [DepthKind] constants for nesting depth checks.
//
// They are the possible values for [DepthContext.Kind] when checking the nesting depth of YAML nodes.
const (
	// DepthKindFlow represents flow-style nesting (inside [] or {}).
	DepthKindFlow DepthKind = "flow"
	// DepthKindBlock represents block-style nesting (inside indentation).
	DepthKindBlock DepthKind = "block"
)

// DepthContext holds context about a nesting depth check.
type DepthContext struct {
	Kind DepthKind
}

// DefaultDepthCheck is the default depth check function.
// It returns an error when depth exceeds 10000.
func DefaultDepthCheck(depth int, _ *DepthContext) error {
	const maxDepth = 10000
	if depth > maxDepth {
		return fmt.Errorf("exceeded max depth of %d", maxDepth)
	}
	return nil
}

// IndentMode supplies loading and dumping defaults.
type IndentMode string

// IndentStyle identifies the characters used for structural indentation.
type IndentStyle string

const (
	IndentStyleAuto   IndentStyle = "auto"
	IndentStyleSpaces IndentStyle = "spaces"
	IndentStyleTabs   IndentStyle = "tabs"
)

// IndentScope controls how long an auto-detected style remains active.
type IndentScope string

const (
	IndentScopeDocument IndentScope = "document"
	IndentScopeStream   IndentScope = "stream"
)

// IndentConfig configures tab-indentation loading and dumping.
type IndentConfig struct {
	Mode      IndentMode
	LoadStyle IndentStyle
	DumpStyle IndentStyle
	Scope     IndentScope
}

// VersionDirective holds the YAML version directive data.
type VersionDirective struct {
	major int8 // The major version number.
	minor int8 // The minor version number.
}

// TagDirective holds the YAML tag directive data.
type TagDirective struct {
	handle []byte // The tag handle.
	prefix []byte // The tag prefix.
}

// Encoding represents the character encoding of a YAML stream.
type Encoding int

// Possible [Encoding] values.
const (
	// ANY_ENCODING lets the parser choose the encoding.
	ANY_ENCODING Encoding = iota

	// UTF8_ENCODING uses UTF-8 encoding (default).
	UTF8_ENCODING
	// UTF16LE_ENCODING uses UTF-16-LE encoding with BOM.
	UTF16LE_ENCODING
	// UTF16BE_ENCODING uses UTF-16-BE encoding with BOM.
	UTF16BE_ENCODING
)

// Mark holds the pointer position.
type Mark struct {
	Index  int // The position index.
	Offset int // Zero-based byte offset in the input, including any BOM.
	Line   int // The position line (1-indexed; 0 means unknown).
	Column int // The position column (1-indexed; 0 means unknown).
}

// shortString returns a compact position string.
// Returns "<unknown position>" when Line is 0 (position not known).
// When Column is 0 (unknown), it is omitted from output ("L{line}");
// otherwise it is displayed as "L{line}.C{col}".
func (m Mark) shortString() string {
	if m.Line == 0 {
		return "<unknown position>"
	}
	if m.Column > 0 {
		return fmt.Sprintf("L%d.C%d", m.Line, m.Column)
	}
	return fmt.Sprintf("L%d", m.Line)
}

// rangeString formats a position range from start mark m to end mark.
// Both marks use shortString for their individual display.
// When marks are on the same line:
//   - Both Column==0: just "L2" (unknown columns, no range shown)
//   - Both Column>0: "L2.C6-C7" (compact column range)
//   - Mixed columns: "L1.C4-L1" (full start with line-only end)
//
// When marks are on different lines: "L1.C8-L2.C3"
func (m Mark) rangeString(end Mark) string {
	start := m.shortString()
	if m.Line == end.Line {
		if m.Column == 0 && end.Column == 0 {
			// Same line, unknown columns: just "L2"
			return start
		}
		if m.Column > 0 && end.Column > 0 {
			if m.Column == end.Column {
				// Same position: just "L2.C6"
				return start
			}
			// Same line with columns: "L2.C6-C7"
			return fmt.Sprintf("%s-C%d", start, end.Column)
		}
	}
	return fmt.Sprintf("%s-%s", start, end.shortString())
}

// styleInt is the underlying type for style constants.
type styleInt int8

// ScalarStyle represents the formatting style of a scalar value.
type ScalarStyle styleInt

// Possible [ScalarStyle] values.
const (
	// ANY_SCALAR_STYLE lets the emitter choose the style.
	ANY_SCALAR_STYLE ScalarStyle = 0

	// PLAIN_SCALAR_STYLE represents the plain scalar style.
	PLAIN_SCALAR_STYLE ScalarStyle = 1 << iota
	// SINGLE_QUOTED_SCALAR_STYLE represents the single-quoted scalar style.
	SINGLE_QUOTED_SCALAR_STYLE
	// DOUBLE_QUOTED_SCALAR_STYLE represents the double-quoted scalar style.
	DOUBLE_QUOTED_SCALAR_STYLE
	// LITERAL_SCALAR_STYLE represents the literal scalar style.
	LITERAL_SCALAR_STYLE
	// FOLDED_SCALAR_STYLE represents the folded scalar style.
	FOLDED_SCALAR_STYLE
)

// SequenceStyle represents the formatting style of a sequence node.
type SequenceStyle styleInt

// Possible [SequenceStyle] values.
const (
	// ANY_SEQUENCE_STYLE lets the emitter choose the style.
	ANY_SEQUENCE_STYLE SequenceStyle = iota

	// BLOCK_SEQUENCE_STYLE represents a block sequence style.
	BLOCK_SEQUENCE_STYLE
	// FLOW_SEQUENCE_STYLE represents a flow sequence style.
	FLOW_SEQUENCE_STYLE
)

// MappingStyle represents the formatting style of a mapping node.
type MappingStyle styleInt

// Possible [MappingStyle] values.
const (
	// ANY_MAPPING_STYLE lets the emitter choose the style.
	ANY_MAPPING_STYLE MappingStyle = iota

	// BLOCK_MAPPING_STYLE represents a block mapping style.
	BLOCK_MAPPING_STYLE
	// FLOW_MAPPING_STYLE represents a flow mapping style.
	FLOW_MAPPING_STYLE
)

// TokenType represents the [Token.Type] of a scanned [Token].
type TokenType int

// Possible [TokenType] values.
const (
	// NO_TOKEN represents an empty token.
	NO_TOKEN TokenType = iota

	// STREAM_START_TOKEN represents a STREAM-START token.
	STREAM_START_TOKEN
	// STREAM_END_TOKEN represents a STREAM-END token.
	STREAM_END_TOKEN
	// VERSION_DIRECTIVE_TOKEN represents a VERSION-DIRECTIVE token.
	VERSION_DIRECTIVE_TOKEN

	// TAG_DIRECTIVE_TOKEN represents a TAG-DIRECTIVE token.
	TAG_DIRECTIVE_TOKEN
	// DOCUMENT_START_TOKEN represents a DOCUMENT-START token.
	DOCUMENT_START_TOKEN
	// DOCUMENT_END_TOKEN represents a DOCUMENT-END token.
	DOCUMENT_END_TOKEN

	// BLOCK_SEQUENCE_START_TOKEN represents a BLOCK-SEQUENCE-START token.
	BLOCK_SEQUENCE_START_TOKEN
	// BLOCK_MAPPING_START_TOKEN represents a BLOCK-MAPPING-START token.
	BLOCK_MAPPING_START_TOKEN
	// BLOCK_END_TOKEN represents a BLOCK-END token.
	BLOCK_END_TOKEN

	// FLOW_SEQUENCE_START_TOKEN represents a FLOW-SEQUENCE-START token.
	FLOW_SEQUENCE_START_TOKEN
	// FLOW_SEQUENCE_END_TOKEN represents a FLOW-SEQUENCE-END token.
	FLOW_SEQUENCE_END_TOKEN
	// FLOW_MAPPING_START_TOKEN represents a FLOW-MAPPING-START token.
	FLOW_MAPPING_START_TOKEN
	// FLOW_MAPPING_END_TOKEN represents a FLOW-MAPPING-END token.
	FLOW_MAPPING_END_TOKEN

	// BLOCK_ENTRY_TOKEN represents a BLOCK-ENTRY token.
	BLOCK_ENTRY_TOKEN
	// FLOW_ENTRY_TOKEN represents a FLOW-ENTRY token.
	FLOW_ENTRY_TOKEN
	// KEY_TOKEN represents a KEY token.
	KEY_TOKEN
	// VALUE_TOKEN represents a VALUE token.
	VALUE_TOKEN

	// ALIAS_TOKEN represents an ALIAS token.
	ALIAS_TOKEN
	// ANCHOR_TOKEN represents an ANCHOR token.
	ANCHOR_TOKEN
	// TAG_TOKEN represents a TAG token.
	TAG_TOKEN
	// SCALAR_TOKEN represents a SCALAR token.
	SCALAR_TOKEN
	// COMMENT_TOKEN represents a COMMENT token.
	COMMENT_TOKEN
)

// Token holds information about a scanning token.
type Token struct {
	// The token type.
	Type TokenType

	// The start/end of the token.
	StartMark, EndMark Mark

	// The stream encoding (for STREAM_START_TOKEN).
	encoding Encoding

	// The alias/anchor/scalar Value or tag/tag directive handle
	// (for ALIAS_TOKEN, ANCHOR_TOKEN, SCALAR_TOKEN, TAG_TOKEN, TAG_DIRECTIVE_TOKEN).
	Value []byte

	// The tag suffix (for TAG_TOKEN).
	suffix []byte

	// The tag directive prefix (for TAG_DIRECTIVE_TOKEN).
	prefix []byte

	// The scalar Style (for SCALAR_TOKEN).
	Style ScalarStyle

	// The version directive major/minor (for VERSION_DIRECTIVE_TOKEN).
	major, minor int8
}

// EventType represents the type of a parsing or emitting event.
type EventType int8

// Event types.
const (
	// NO_EVENT represents an empty event.
	NO_EVENT EventType = iota
	// STREAM_START_EVENT represents a STREAM-START event.
	STREAM_START_EVENT
	// STREAM_END_EVENT represents a STREAM-END event.
	STREAM_END_EVENT
	// DOCUMENT_START_EVENT represents a DOCUMENT-START event.
	DOCUMENT_START_EVENT
	// DOCUMENT_END_EVENT represents a DOCUMENT-END event.
	DOCUMENT_END_EVENT
	// ALIAS_EVENT represents an ALIAS event.
	ALIAS_EVENT
	// SCALAR_EVENT represents a SCALAR event.
	SCALAR_EVENT
	// SEQUENCE_START_EVENT represents a SEQUENCE-START event.
	SEQUENCE_START_EVENT
	// SEQUENCE_END_EVENT represents a SEQUENCE-END event.
	SEQUENCE_END_EVENT
	// MAPPING_START_EVENT represents a MAPPING-START event.
	MAPPING_START_EVENT
	// MAPPING_END_EVENT represents a MAPPING-END event.
	MAPPING_END_EVENT
	// TAIL_COMMENT_EVENT represents a TAIL-COMMENT event.
	TAIL_COMMENT_EVENT
)

// Span covers one comment from '#' up to but not including its line break.
type Span struct {
	Start, End int
}

// Event holds information about a parsing or emitting event.
type Event struct {
	// The event type.
	Type EventType

	// The start and end of the event.
	StartMark, EndMark Mark

	// The document encoding (for STREAM_START_EVENT).
	encoding Encoding

	// The version directive (for DOCUMENT_START_EVENT).
	versionDirective *VersionDirective

	// The list of tag directives (for DOCUMENT_START_EVENT).
	tagDirectives []TagDirective

	// The comments hold one '#' for each comment line. The spans locate the text.
	HeadComment                     []byte
	LineComment                     []byte
	FootComment                     []byte
	TailComment                     []byte
	HeadSpans, LineSpans, FootSpans []Span

	// The Anchor (for SCALAR_EVENT, SEQUENCE_START_EVENT, MAPPING_START_EVENT, ALIAS_EVENT).
	Anchor []byte

	// The Tag (for SCALAR_EVENT, SEQUENCE_START_EVENT, MAPPING_START_EVENT).
	Tag []byte

	// The scalar Value (for SCALAR_EVENT).
	Value []byte
	// Byte offset of the scalar token, excluding tag and anchor properties.
	ScalarOffset int

	// Is the document start/end indicator Implicit, or the tag optional?
	// (for DOCUMENT_START_EVENT, DOCUMENT_END_EVENT, SEQUENCE_START_EVENT, MAPPING_START_EVENT, SCALAR_EVENT).
	Implicit bool

	// Is the tag optional for any non-plain style? (for SCALAR_EVENT).
	quoted_implicit bool

	// The Style (for SCALAR_EVENT, SEQUENCE_START_EVENT, MAPPING_START_EVENT).
	Style Style
}
