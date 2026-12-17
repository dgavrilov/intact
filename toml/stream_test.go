package toml_test

import (
	"testing"
	"time"

	"github.com/dgavrilov/intact"
)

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
