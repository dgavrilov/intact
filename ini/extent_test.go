package ini

import "testing"

func TestExtents(t *testing.T) {
	const src = "x=1\n\n; head\n[s] ; line\na = 1 ; c\n; foot\n\n; detached\n"
	root, err := backend{}.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	text := func(from, to int) string { return src[from:to] }
	x, s := root.Children[0], root.Children[1]
	if got := text(x.From, x.To); got != "x=1\n" {
		t.Fatalf("key %q", got)
	}
	if got := text(s.From, s.To); got != "; head\n[s] ; line\na = 1 ; c\n; foot\n" {
		t.Fatalf("section %q", got)
	}
	if a := s.Children[0]; text(a.From, a.To) != "a = 1 ; c\n" {
		t.Fatalf("inner key %q", text(a.From, a.To))
	}
}
