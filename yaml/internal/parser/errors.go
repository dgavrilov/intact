// Adapted from go.yaml.in/yaml/v4 v4.0.0.
// Modified for intact: event parser subset with byte offsets and comment spans.
// From internal/libyaml/errors.go
// Copyright 2025 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package parser

import "fmt"

// Stage identifies the processing stage where an error occurred during YAML
// loading or dumping.
type Stage string

const (
	// Load stages
	ReaderStage      Stage = "reader"      // Input reading and encoding
	ScannerStage     Stage = "scanner"     // Tokenization
	ParserStage      Stage = "parser"      // Event stream parsing
	ComposerStage    Stage = "composer"    // Node tree construction
	ResolverStage    Stage = "resolver"    // Tag resolution
	ConstructorStage Stage = "constructor" // Go value construction

	// Dump stages
	RepresenterStage Stage = "representer" // Go value to Node tree
	SerializerStage  Stage = "serializer"  // Node tree to events
	EmitterStage     Stage = "emitter"     // Events to YAML bytes
	WriterStage      Stage = "writer"      // Output writing
)

// LoadError represents an error that occurred while loading a YAML document.
//
// It provides detailed location information and identifies the processing
// stage where the error occurred.
type LoadError struct {
	// Stage identifies the processing stage where the error occurred.
	Stage Stage
	// Message provides a description of the error.
	Message string

	// Position information

	// Mark is the primary position in the input where the error occurred.
	Mark Mark
	// ContextMark is an optional context position (e.g., start of construct)
	ContextMark Mark
	// ContextMsg is an optional message describing the context of the error.
	ContextMsg string

	// Error chaining
	err error // Underlying error (for Unwrap support)

	// formatter is an optional function that controls the error string
	// representation. Set by the error-format plugin via Options.FormatLoadError.
	formatter func(*LoadError) string
}

// Error returns the error message with stage and position information.
// If a formatter is set (via the error-format plugin), it is called instead.
// Default format: "go-yaml load error in <stage> at L:C: <message>"
// Or with context: "go-yaml load error in <stage> (<ctx>) at L:C-L:C: <message>"
func (e *LoadError) Error() string {
	if e.formatter != nil {
		return e.formatter(e)
	}
	if len(e.ContextMsg) > 0 {
		return fmt.Sprintf("go-yaml load error in %s (%s) at %s: %s",
			e.Stage, e.ContextMsg, e.ContextMark.rangeString(e.Mark), e.Message)
	}
	return fmt.Sprintf("go-yaml load error in %s at %s: %s",
		e.Stage, e.Mark.shortString(), e.Message)
}

// Unwrap returns the underlying error.
func (e *LoadError) Unwrap() error {
	return e.err
}
