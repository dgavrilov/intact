package parser_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/dgavrilov/intact/yaml/internal/parser"
)

func spanText(src string, spans []parser.Span) string {
	parts := make([]string, len(spans))
	for i, s := range spans {
		parts[i] = src[s.Start:s.End]
	}
	return strings.Join(parts, "\n")
}

func TestAnchorAndAliasComments(t *testing.T) {
	t.Parallel()
	const src = "# title\r\nключ: &x 'ёж' # original\r\ncopy: *x # alias\r\n# end\r\n"
	p := parser.NewParser()
	p.SetInputString([]byte(src))
	var e parser.Event
	for _, kind := range []parser.EventType{
		parser.STREAM_START_EVENT, parser.DOCUMENT_START_EVENT, parser.MAPPING_START_EVENT,
		parser.SCALAR_EVENT, parser.SCALAR_EVENT, parser.SCALAR_EVENT, parser.ALIAS_EVENT,
		parser.MAPPING_END_EVENT, parser.DOCUMENT_END_EVENT, parser.STREAM_END_EVENT,
	} {
		if err := p.Parse(&e); err != nil {
			t.Fatal(err)
		}
		if e.Type != kind {
			t.Fatalf("event type %d, want %d", e.Type, kind)
		}
		switch e.Type {
		case parser.SCALAR_EVENT:
			switch e.StartMark.Line {
			case 2:
				if e.StartMark.Column == 1 {
					if string(e.Value) != "ключ" || spanText(src, e.HeadSpans) != "# title" {
						t.Fatalf("unexpected key: %+v", e)
					}
				} else if string(e.Value) != "ёж" || string(e.Anchor) != "x" || spanText(src, e.LineSpans) != "# original" {
					t.Fatalf("unexpected anchored value: %+v", e)
				}
			case 3:
				if string(e.Value) != "copy" || len(e.Anchor) != 0 || len(e.LineSpans) != 0 {
					t.Fatalf("unexpected alias key: %+v", e)
				}
			default:
				t.Fatalf("unexpected scalar line %d", e.StartMark.Line)
			}
		case parser.ALIAS_EVENT:
			if string(e.Anchor) != "x" || spanText(src, e.LineSpans) != "# alias" || spanText(src, e.FootSpans) != "# end" {
				t.Fatalf("unexpected alias: %+v", e)
			}
		}
	}
	if err := p.Parse(&e); !errors.Is(err, io.EOF) {
		t.Fatalf("after stream end: %v", err)
	}
}

func TestCommentSeparation(t *testing.T) {
	t.Parallel()
	for _, newline := range []string{"\n", "\r\n"} {
		for _, gap := range []string{"", newline} {
			src := "# title" + newline + gap + "key: value"
			p := parser.NewParser()
			p.SetInputString([]byte(src))
			var e parser.Event
			var document string
			for e.Type != parser.SCALAR_EVENT {
				if err := p.Parse(&e); err != nil {
					t.Fatal(err)
				}
				if e.Type == parser.DOCUMENT_START_EVENT {
					document = spanText(src, e.HeadSpans)
				}
			}
			key := spanText(src, e.HeadSpans)
			wantDocument, wantKey := "", "# title"
			if gap != "" {
				wantDocument, wantKey = wantKey, wantDocument
			}
			if document != wantDocument || key != wantKey {
				t.Fatalf("newline %q, gap %q: document %q, key %q", newline, gap, document, key)
			}
		}
	}
}

func TestUnclosedSequence(t *testing.T) {
	t.Parallel()
	p := parser.NewParser()
	p.SetInputString([]byte("items: [one, two"))
	var e parser.Event
	for {
		err := p.Parse(&e)
		if err == nil {
			continue
		}
		var loadErr *parser.LoadError
		if !errors.As(err, &loadErr) {
			t.Fatalf("want syntax error, got %v", err)
		}
		return
	}
}
