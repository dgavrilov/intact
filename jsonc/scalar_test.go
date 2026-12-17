package jsonc_test

import (
	"encoding/json"
	"errors"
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
