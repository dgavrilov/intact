package yaml

import (
	"errors"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
)

func TestCheckTimes(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("", 3*3600))
	for name, tc := range map[string]struct {
		value any
		fails bool
	}{
		"scalar":         {at, false},
		"same offset":    {map[string]any{"a": []any{1, at, at}}, false},
		"two offsets":    {[]any{at, at.UTC()}, true},
		"offset seconds": {map[string]any{"a": at.In(time.FixedZone("", 3601))}, true},
		"no times":       {map[string]any{"a": 1}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := checkTimes(tc.value); (err != nil) != tc.fails || err != nil && !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("got %v, want failure %v", err, tc.fails)
			}
		})
	}
}
