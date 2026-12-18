package jsonc_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestLargeIntegerKeepsPrecision(t *testing.T) {
	const src = `{"id": 9223372036854775809}`
	d := parse(t, src)
	id := d.At("id")
	v, err := id.Value()
	if err != nil {
		t.Fatal(err)
	}
	check(t, d, id.Set(v), src)
	if d.Modified() || id.Kind() != intact.Integer {
		t.Fatalf("modified=%v kind=%v", d.Modified(), id.Kind())
	}
	if _, err = id.AsInt(); !errors.Is(err, intact.ErrOutOfRange) {
		t.Fatal(err)
	}
	check(t, d, id.Set(json.Number("18446744073709551616")), `{"id": 18446744073709551616}`)
}

func TestFloatOutsideRangeKeepsToken(t *testing.T) {
	for _, token := range []string{"1e-999", "-0.01E-325", "2e-324", "1e999"} {
		t.Run(token, func(t *testing.T) {
			d := parse(t, token)
			n := d.At()
			v, err := n.Value()
			if err != nil || v != json.Number(token) || n.Kind() != intact.Float {
				t.Fatalf("kind=%v value=%#v err=%v", n.Kind(), v, err)
			}
			if _, err := n.AsFloat(); !errors.Is(err, intact.ErrOutOfRange) {
				t.Fatalf("AsFloat: %v", err)
			}
			check(t, d, n.Set(v), token)
			if d.Modified() {
				t.Fatal("setting the same token modified the document")
			}
			zero := parse(t, "0.0")
			check(t, zero, zero.At().Set(v), token)
		})
	}
}

func TestRepresentableTinyFloats(t *testing.T) {
	for token, want := range map[string]float64{
		"0e-999":     0,
		"-0.00E+999": math.Copysign(0, -1),
		"5e-324":     math.SmallestNonzeroFloat64,
	} {
		d := parse(t, token)
		n := d.At()
		if got, err := n.AsFloat(); err != nil || math.Float64bits(got) != math.Float64bits(want) {
			t.Fatalf("%s: got %v (%v), want %v", token, got, err, want)
		}
		check(t, d, n.Set(json.Number(token)), token)
	}
}

func TestInvalidNumberEdits(t *testing.T) {
	const src = `[123]`
	for _, token := range []json.Number{"", "+123", "01", "1.", ".5", "1e", " 1", "1 ", "NaN", "null", "0x1p2"} {
		d := parse(t, src)
		for _, v := range []any{token, map[string][]json.Number{"items": {"1", token}}} {
			if err := d.At(0).Set(v); !errors.Is(err, intact.ErrTypeMismatch) {
				t.Fatalf("Set(%#v): %v", v, err)
			}
			if err := d.At().Insert(0, v); !errors.Is(err, intact.ErrTypeMismatch) {
				t.Fatalf("Insert(%#v): %v", v, err)
			}
			check(t, d, nil, src)
		}
	}
}
