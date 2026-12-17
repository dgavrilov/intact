package parser_test

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/dgavrilov/intact/yaml/internal/parser"
)

func parseEvents(t *testing.T, src []byte) []parser.Event {
	t.Helper()
	p := parser.NewParser()
	p.SetInputString(src)
	var events []parser.Event
	for {
		var e parser.Event
		if err := p.Parse(&e); err != nil {
			t.Fatal(err)
		}
		if e.StartMark.Offset < 0 || e.EndMark.Offset < e.StartMark.Offset || e.EndMark.Offset > len(src) {
			t.Fatalf("event %d outside input: %d:%d", e.Type, e.StartMark.Offset, e.EndMark.Offset)
		}
		events = append(events, e)
		if e.Type == parser.STREAM_END_EVENT {
			return events
		}
	}
}

func TestCommentSpans(t *testing.T) {
	t.Parallel()
	for _, nl := range []string{"\n", "\r\n", "\r"} {
		src := strings.Join([]string{"# doc", "", "# ключ", "# второй  ", "ключ: &x 'ёж' # строка", "copy: *x # ссылка", "# конец"}, nl)
		var got []string
		for _, e := range parseEvents(t, []byte(src)) {
			owner := string(e.Value)
			if e.Type == parser.ALIAS_EVENT {
				owner = src[e.StartMark.Offset:e.EndMark.Offset]
			}
			if e.Type == parser.DOCUMENT_START_EVENT {
				owner = "doc"
			}
			for _, span := range e.HeadSpans {
				got = append(got, owner+" head "+src[span.Start:span.End])
			}
			for _, span := range e.LineSpans {
				got = append(got, owner+" line "+src[span.Start:span.End])
			}
			for _, span := range e.FootSpans {
				got = append(got, owner+" foot "+src[span.Start:span.End])
			}
		}
		want := []string{"doc head # doc", "ключ head # ключ", "ключ head # второй  ", "ёж line # строка", "*x line # ссылка", "*x foot # конец"}
		if !slices.Equal(got, want) {
			t.Errorf("newline %q: got %q, want %q", nl, got, want)
		}
	}
}

func TestScalarByteOffsets(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("界", 2100)
	for _, nl := range []string{"\n", "\r\n", "\r"} {
		block := "|- # block" + nl + "  " + long + nl
		src := "\ufeffключ: " + block + "next: ['\U00010348', \"#文字\"] # 終"
		var scalars, comments []string
		for _, e := range parseEvents(t, []byte(src)) {
			if e.Type == parser.SCALAR_EVENT {
				scalars = append(scalars, src[e.StartMark.Offset:e.EndMark.Offset])
			}
			for _, s := range e.LineSpans {
				comments = append(comments, src[s.Start:s.End])
			}
		}
		want := []string{"ключ", block, "next", "'\U00010348'", "\"#文字\""}
		if !slices.Equal(scalars, want) || !slices.Equal(comments, []string{"# block", "# 終"}) {
			t.Errorf("newline %q: scalar spans match: %t, comments: %q", nl, slices.Equal(scalars, want), comments)
		}
	}
}

func TestUTF16Offsets(t *testing.T) {
	t.Parallel()
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		var src []byte
		for _, unit := range utf16.Encode([]rune("\ufeffa: \U00010348\r\nb: ж # x")) {
			var buf [2]byte
			order.PutUint16(buf[:], unit)
			src = append(src, buf[:]...)
		}
		var spans []parser.Span
		for _, e := range parseEvents(t, src) {
			if e.Type == parser.SCALAR_EVENT {
				spans = append(spans, parser.Span{Start: e.StartMark.Offset, End: e.EndMark.Offset})
			}
			spans = append(spans, e.LineSpans...)
		}
		want := []parser.Span{{Start: 2, End: 4}, {Start: 8, End: 12}, {Start: 16, End: 18}, {Start: 22, End: 24}, {Start: 26, End: 32}}
		if !slices.Equal(spans, want) {
			t.Errorf("%s: got %v, want %v", order, spans, want)
		}
	}
}
