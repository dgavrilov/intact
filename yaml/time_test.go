package yaml

import (
	"testing"
	"time"
)

func TestWantTimesCollects(t *testing.T) {
	at := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("", 3*3600))
	for name, v := range map[string]any{
		"scalar": at,
		"nested": map[string]any{"a": []any{1, at}},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := wantTimes(v)
			if err != nil || len(want) != 1 {
				t.Fatalf("got %v, %v", want, err)
			}
		})
	}
	if want, err := wantTimes(map[string]any{"a": 1}); err != nil || want != nil {
		t.Fatalf("got %v, %v", want, err)
	}
}
