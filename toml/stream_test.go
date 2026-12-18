package toml_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func TestErrorPosition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ src, pos string }{
		{"a=1\r\n\"я\" = ?", "line 2, column 7"},
		{"a=1\n  a=2", "line 2, column 3"},
		{"x=2023-02-29", "line 1, column 11"},
		{"x=[1,", "line 1, column 6"},
	} {
		_, err := toml.Parse([]byte(tc.src))
		if !errors.Is(err, intact.ErrSyntax) || !strings.Contains(err.Error(), tc.pos) {
			t.Errorf("%q: want syntax error at %s, got %v", tc.src, tc.pos, err)
		}
	}
}

func TestTreeDepth(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		strings.Repeat("x.", 255) + "x=1",
		"x=" + strings.Repeat("[", 255) + "1" + strings.Repeat("]", 255),
		"[[" + strings.Repeat("x.", 253) + "x]]\ny=1",
	} {
		d := parse(t, src)
		v, err := d.At().Value()
		must(t, err)
		must(t, d.At().Set(v))
		exact(t, d, src)
	}
	for _, src := range []string{
		strings.Repeat("x.", 256) + "x=1",
		"x=" + strings.Repeat("[", 256) + "1" + strings.Repeat("]", 256),
		"x=" + strings.Repeat("[", 257) + strings.Repeat("]", 257),
		"[[" + strings.Repeat("x.", 254) + "x]]\ny=1",
		"[a]\nb={" + strings.Repeat("x.", 254) + "x=1}",
	} {
		if _, err := toml.Parse([]byte(src)); !errors.Is(err, intact.ErrUnsupported) {
			t.Errorf("expected depth error, got %v", err)
		}
	}
}

func TestNumericLimits(t *testing.T) {
	t.Parallel()
	const src = "x=[-9223372036854775808,9223372036854775807,-0.0]"
	d := parse(t, src)
	for i, want := range []int64{math.MinInt64, math.MaxInt64} {
		got, err := d.At("x", i).AsInt()
		must(t, err)
		if got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
	v, err := d.At("x", 2).Value()
	must(t, err)
	if f, ok := v.(float64); !ok || !math.Signbit(f) {
		t.Fatalf("lost negative zero: %v", v)
	}
	for _, n := range []string{"9223372036854775808", "-9223372036854775809", "1e400"} {
		if _, err := toml.Parse([]byte("x=" + n)); !errors.Is(err, intact.ErrSyntax) {
			t.Errorf("%s: got %v", n, err)
		}
	}
}

// More than keyIndexMin keys switch duplicate detection to a key index.
func TestManyTables(t *testing.T) {
	t.Parallel()
	var src strings.Builder
	for i := range 40 {
		fmt.Fprintf(&src, "[t.s%d]\nk = %d\n", i, i)
	}
	if _, err := toml.Parse([]byte(src.String() + "[t.s7]\n")); !errors.Is(err, intact.ErrSyntax) {
		t.Fatalf("duplicate table: got %v", err)
	}
	d := parse(t, src.String())
	must(t, d.At("t", "s0", "new").Set(int64(1)))
	out, err := d.Bytes()
	must(t, err)
	if !strings.HasPrefix(string(out), "[t.s0]\nk = 0\nnew = 1\n[t.s1]\n") {
		t.Fatalf("new key is not in its table: %.40q", out)
	}
}

func TestRangeErrors(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"x = 9223372036854775808": "syntax error: TOML: line 1, column 5: integer outside int64",
		"x = 1e400":               "syntax error: TOML: line 1, column 5: number outside float64",
	} {
		if _, err := toml.Parse([]byte(src)); err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s: got %v", src, err)
		}
	}
}

func TestNestedTableEdits(t *testing.T) {
	t.Parallel()
	const first = "[[a]]\n[[a.b]]\nx=1\n"
	const second = "[[a]]\r\n[[a.b]]\r\nx=2 # keep\r\n"
	d := parse(t, first+second)
	b := d.At("a", 1, "b")
	must(t, b.Append(map[string]int{"x": 3}))
	must(t, b.At(0, "x").Rename("y"))
	must(t, b.At(1).Delete())
	exact(t, d, first+"[[a]]\r\n[[a.b]]\r\ny=2 # keep\r\n")
}

func TestInlineTableTrivia(t *testing.T) {
	t.Parallel()
	const src = "a={x=1, y=2,\r\n # head\n z=3, # tail\r\n}\n"
	d := parse(t, src)
	must(t, d.At("a", "y").Set(4))
	must(t, d.At("a", "z").Rename("k"))
	exact(t, d, "a={x=1, y=4,\r\n # head\n k=3, # tail\r\n}\n")
}

func TestNativeValues(t *testing.T) {
	const src = "x=[1979-05-27, 07:32:00, 1979-05-27 07:32:00, 1979-05-27T07:32:00Z, 0xFE, 1_000, true]"
	d := parse(t, src)
	x := d.At("x")
	want := []intact.Kind{intact.Date, intact.Time, intact.DateTime, intact.DateTime, intact.Integer, intact.Integer, intact.Bool}
	for i, n := range x.Elements() {
		if n.Kind() != want[i] {
			t.Fatalf("element %d: %v", i, n.Kind())
		}
		v, err := n.Value()
		must(t, err)
		must(t, n.Set(v))
	}
	must(t, x.At(4).Set(254))
	exact(t, d, src)
	must(t, x.At(3).Set(time.Date(2026, 12, 16, 1, 2, 3, 0, time.UTC)))
	must(t, x.At(4).Delete())
	exact(t, d, "x=[1979-05-27, 07:32:00, 1979-05-27 07:32:00, 2026-12-16T01:02:03Z, 1_000, true]")
}
