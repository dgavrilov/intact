package toml_test

import (
	"encoding"
	"errors"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func TestMarshalInvalidLocalTimeValues(t *testing.T) {
	date := toml.LocalDate{Year: 2000, Month: 2, Day: 29}
	badDate := toml.LocalDate{Year: 1900, Month: 2, Day: 29}
	lossy := toml.LocalTime{Nanosecond: 123000001, Precision: 3}
	for _, v := range []encoding.TextMarshaler{
		badDate,
		toml.LocalDate{Year: 10000, Month: 1, Day: 1},
		toml.LocalTime{Hour: -1},
		toml.LocalTime{Minute: 60},
		toml.LocalTime{Second: 60},
		toml.LocalTime{Nanosecond: 1e9},
		toml.LocalTime{Precision: -1},
		toml.LocalTime{Precision: 10},
		lossy,
		toml.LocalDateTime{LocalDate: badDate},
		toml.LocalDateTime{LocalDate: date, LocalTime: lossy},
	} {
		if text, err := v.MarshalText(); !errors.Is(err, intact.ErrOutOfRange) {
			t.Errorf("%#v: got %q, %v; want ErrOutOfRange", v, text, err)
		}
	}
}

func TestMarshalAutoPrecision(t *testing.T) {
	dt := toml.LocalDateTime{
		LocalDate: toml.LocalDate{Year: 2000, Month: 2, Day: 29},
		LocalTime: toml.LocalTime{Nanosecond: 120000},
	}
	text, err := dt.MarshalText()
	must(t, err)
	if string(text) != "2000-02-29T00:00:00.00012" {
		t.Fatalf("marshaled date-time: %q", text)
	}
	var got toml.LocalDateTime
	must(t, got.UnmarshalText(text))
	dt.Precision = 5
	if got != dt {
		t.Fatalf("got %#v, want %#v", got, dt)
	}
}

func TestLocalDateText(t *testing.T) {
	var date toml.LocalDate
	must(t, date.UnmarshalText([]byte("2000-02-29")))
	zone := time.FixedZone("east", 3*3600)
	if got := date.AsTime(zone); got != time.Date(2000, time.February, 29, 0, 0, 0, 0, zone) {
		t.Fatal(got)
	}
	text, err := date.MarshalText()
	must(t, err)
	if string(text) != "2000-02-29" {
		t.Fatalf("marshaled date: %q", text)
	}
	for _, input := range []string{"1900-02-29", "2000-04-31", "2000-01-00", "2000-1-01", "2000-02-29T00:00"} {
		t.Run(input, func(t *testing.T) {
			before := date
			if date.UnmarshalText([]byte(input)) == nil || date != before {
				t.Fatalf("invalid date %q was accepted or changed the receiver: %v", input, date)
			}
		})
	}
}

func TestLocalTimeText(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  toml.LocalTime
		text  string
	}{
		{"08:05", toml.LocalTime{Hour: 8, Minute: 5}, "08:05:00"},
		{"00:00:00.000", toml.LocalTime{Precision: 3}, "00:00:00.000"},
		{"00:00:00.0100", toml.LocalTime{Nanosecond: 10000000, Precision: 4}, "00:00:00.0100"},
		{"00:00:00.1234567899", toml.LocalTime{Nanosecond: 123456789, Precision: 9}, "00:00:00.123456789"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var clock toml.LocalTime
			must(t, clock.UnmarshalText([]byte(tc.input)))
			if clock != tc.want {
				t.Fatalf("got %#v, want %#v", clock, tc.want)
			}
			text, err := clock.MarshalText()
			must(t, err)
			if string(text) != tc.text {
				t.Fatalf("got %q, want %q", text, tc.text)
			}
		})
	}
	for _, input := range []string{"24:00", "12:60", "12:34:60", "12:34.5", "12:34:56.", "12:34:56.1Z", "12:34:56x"} {
		t.Run(input, func(t *testing.T) {
			var clock toml.LocalTime
			if clock.UnmarshalText([]byte(input)) == nil {
				t.Fatalf("accepted invalid local time %q", input)
			}
		})
	}
}

func TestLocalDateTimeText(t *testing.T) {
	var dt toml.LocalDateTime
	must(t, dt.UnmarshalText([]byte("2024-02-29 03:04:05.060")))
	zone := time.FixedZone("west", -5*3600)
	if got := dt.AsTime(zone); got != time.Date(2024, time.February, 29, 3, 4, 5, 60000000, zone) {
		t.Fatal(got)
	}
	text, err := dt.MarshalText()
	must(t, err)
	if string(text) != "2024-02-29T03:04:05.060" {
		t.Fatalf("marshaled date-time: %q", text)
	}
	for _, input := range []string{"2024-02-29X03:04", "2024-02-29t03:04Z", "2024-02-29T03:04:05+02:00"} {
		t.Run(input, func(t *testing.T) {
			before := dt
			if dt.UnmarshalText([]byte(input)) == nil || dt != before {
				t.Fatalf("invalid date-time %q was accepted or changed the receiver: %v", input, dt)
			}
		})
	}
}
