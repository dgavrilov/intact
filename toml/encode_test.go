package toml_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func TestSetKeepsValueStyle(t *testing.T) {
	t.Parallel()
	at := time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC)
	local := toml.LocalDateTime{LocalDate: toml.LocalDate{Year: 2001, Month: 2, Day: 3}}
	for name, tc := range map[string]struct {
		src  string
		v    any
		want string
	}{
		"basic multiline":       {"a = \"\"\"\nx\"\"\"\n", "p\nq", "a = \"\"\"\np\nq\"\"\"\n"},
		"literal with CRLF":     {"a = '''\r\nx'''\r\n", "p\r\nq", "a = '''\r\np\r\nq'''\r\n"},
		"leading line break":    {"a = '''x'''\n", "\np", "a = '''\n\np'''\n"},
		"literal cannot hold":   {"a = '''x'''\n", "it'''s", "a = \"\"\"it'''s\"\"\"\n"},
		"quotes and escapes":    {"a = \"\"\"x\"\"\"\n", "q\"\"\\\x01\tz\"", "a = \"\"\"q\\\"\"\\\\\\u0001\tz\\\"\"\"\"\n"},
		"lone carriage return":  {"a = '''x'''\n", "a\rb", "a = \"\"\"a\\rb\"\"\"\n"},
		"hexadecimal":           {"a = 0xAB\n", int64(255), "a = 0xFF\n"},
		"binary":                {"a = 0b1\n", int64(5), "a = 0b101\n"},
		"negative octal":        {"a = 0o7\n", int64(-5), "a = -5\n"},
		"date-time with space":  {"a = 1979-05-27 07:32:00Z\n", at, "a = 2000-01-02 03:04:05Z\n"},
		"local date-time t":     {"a = 1979-05-27t07:32:00\n", local, "a = 2001-02-03t00:00:00\n"},
		"single-line unchanged": {"a = 'x'\n", "it's", "a = \"it's\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			must(t, d.At("a").Set(tc.v))
			exact(t, d, tc.want)
			if got, err := d.At("a").Value(); err != nil || got != tc.v {
				t.Fatalf("read back %#v, %v", got, err)
			}
		})
	}
}

func TestNormalizeLocalTimeOwnership(t *testing.T) {
	d := parse(t, "x=1")
	clock := toml.LocalTime{Nanosecond: 500000000}
	clocks := []any{clock}
	input := map[string]any{"clock": clock, "clocks": clocks}
	must(t, d.At("x").Set(input))
	if input["clock"] != clock || clocks[0] != clock {
		t.Fatalf("Set normalized caller's data: %#v", input)
	}
	clock.Precision = 1
	for _, path := range [][]any{{"x", "clock"}, {"x", "clocks", 0}} {
		got, err := d.At(path...).Value()
		must(t, err)
		if got != clock {
			t.Fatalf("%v: got %#v, want %#v", path, got, clock)
		}
	}
}

func TestInsertLossyLocalTime(t *testing.T) {
	d := parse(t, "x=[]")
	clock := toml.LocalTime{Nanosecond: 1, Precision: 8}
	err := d.At("x").Insert(0, clock)
	if !errors.Is(err, intact.ErrOutOfRange) {
		t.Fatalf("got %v, want ErrOutOfRange", err)
	}
	exact(t, d, "x=[]")
}

func TestRenderValues(t *testing.T) {
	date := toml.LocalDate{Year: 2026, Month: 12, Day: 16}
	clock := toml.LocalTime{Hour: 1, Minute: 2, Second: 3, Nanosecond: 500000000, Precision: 3}
	badClock := toml.LocalTime{Precision: -1}
	fineClock := toml.LocalTime{Nanosecond: 120000}
	badDay := toml.LocalDate{Year: 2023, Month: 4, Day: 31}
	badHour := toml.LocalTime{Hour: 24}
	x := []any{"x"}
	runEdits(t, []editCase{
		{"escapes", "x=1", x, set("a\"b\\\n\x7f\x01"), `x="a\"b\\\n\u007f\u0001"`, nil},
		{"literal with quote", "x='a'", x, set("it's"), `x="it's"`, nil},
		{"html characters", "x=1", x, set("a?b=1&c=<d>\n"), `x="a?b=1&c=<d>\n"`, nil},
		{"literal with tab", "x='a'", x, set("tab\there"), "x='tab\there'", nil},
		{"literal with control", "x='a'", x, set("ctl\x01"), `x="ctl\u0001"`, nil},
		{"literal with DEL", "x='a'", x, set("del\x7f"), `x="del\u007f"`, nil},
		{"integer", "x=1", x, set(-5), "x=-5", nil},
		{"bool", "x=1", x, set(false), "x=false", nil},
		{"whole float", "x=1", x, set(2.0), "x=2.0", nil},
		{"large float", "x=1", x, set(1.5e300), "x=1.5e+300", nil},
		{"small float", "x=1", x, set(1e-7), "x=1e-07", nil},
		{"nan", "x=1", x, set(math.NaN()), "x=nan", nil},
		{"inf", "x=1", x, set(math.Inf(1)), "x=inf", nil},
		{"negative inf", "x=1", x, set(math.Inf(-1)), "x=-inf", nil},
		{"offset date-time", "x=1", x, set(time.Date(2026, 1, 2, 3, 4, 5, 6000, time.FixedZone("", 5*3600+30*60))),
			"x=2026-01-02T03:04:05.000006+05:30", nil},
		{"second offset", "x=1", x, set(time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", 30))), "", intact.ErrUnsupported},
		{"year out of range", "x=1", x, set(time.Date(10000, 1, 2, 3, 4, 5, 0, time.UTC)), "", intact.ErrOutOfRange},
		{"local date", "x=1", x, set(date), "x=2026-12-16", nil},
		{"local time", "x=1", x, set(clock), "x=01:02:03.500", nil},
		{"time precision", "x=1", x, set(toml.LocalTime{Hour: 1, Precision: 10}), "", intact.ErrOutOfRange},
		{"auto precision", "x=1", x, set(toml.LocalTime{Hour: 1, Nanosecond: 500000000}), "x=01:00:00.5", nil},
		{"auto precision date-time", "x=1", x, set(toml.LocalDateTime{LocalDate: date, LocalTime: fineClock}), "x=2026-12-16T00:00:00.00012", nil},
		{"auto precision in array", "x=1", x, set([]any{toml.LocalTime{Nanosecond: 1}}), "x=[00:00:00.000000001]", nil},
		{"precision drops digits", "x=1", x, set(toml.LocalTime{Nanosecond: 500000001, Precision: 3}), "", intact.ErrOutOfRange},
		{"local date-time", "x=1", x, set(toml.LocalDateTime{LocalDate: date, LocalTime: clock}), "x=2026-12-16T01:02:03.500", nil},
		{"date-time precision", "x=1", x, set(toml.LocalDateTime{LocalDate: date, LocalTime: badClock}), "", intact.ErrOutOfRange},
		{"nested", "x=1", x, set([]any{[]any{1, "a"}, map[string]any{"b c": []any{}, "d": map[string]any{}}}),
			`x=[[1, "a"], {"b c" = [], d = {}}]`, nil},
		{"bad element", "x=1", x, set([]any{1, struct{}{}}), "", intact.ErrUnsupported},
		{"number field", "x=1", x, set(map[string]any{"a": json.Number("1")}), "x={a = 1}", nil},
		{"number", "x=1", x, set(json.Number("2")), "x=2", nil},
		{"invalid day", "x=1", x, set(toml.LocalDate{Year: 2024, Month: 2, Day: 31}), "", intact.ErrOutOfRange},
		{"leap day", "x=1", x, set(toml.LocalDate{Year: 2024, Month: 2, Day: 29}), "x=2024-02-29", nil},
		{"invalid month", "x=1", x, set(toml.LocalDate{Year: 2024, Month: 13, Day: 1}), "", intact.ErrOutOfRange},
		{"date year", "x=1", x, set(toml.LocalDate{Year: 10000, Month: 1, Day: 1}), "", intact.ErrOutOfRange},
		{"negative year", "x=1", x, set(toml.LocalDate{Year: -1, Month: 1, Day: 1}), "", intact.ErrOutOfRange},
		{"hour", "x=1", x, set(toml.LocalTime{Hour: 24}), "", intact.ErrOutOfRange},
		{"minute", "x=1", x, set(toml.LocalTime{Minute: 60}), "", intact.ErrOutOfRange},
		{"second", "x=1", x, set(toml.LocalTime{Second: 60}), "", intact.ErrOutOfRange},
		{"nanosecond", "x=1", x, set(toml.LocalTime{Nanosecond: 1e9, Precision: 9}), "", intact.ErrOutOfRange},
		{"negative nanosecond", "x=1", x, set(toml.LocalTime{Nanosecond: -1, Precision: 9}), "", intact.ErrOutOfRange},
		{"date-time day", "x=1", x, set(toml.LocalDateTime{LocalDate: badDay, LocalTime: clock}), "", intact.ErrOutOfRange},
		{"date-time hour", "x=1", x, set(toml.LocalDateTime{LocalDate: date, LocalTime: badHour}), "", intact.ErrOutOfRange},
		{"struct", "x=1", x, set(struct{ A int }{1}), "", intact.ErrUnsupported},
	})
}
