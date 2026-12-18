package intact_test

import (
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
	"github.com/dgavrilov/intact/yaml"
)

func TestEmptyLineComment(t *testing.T) {
	t.Parallel()
	t.Run("ini semicolon", emptyLine(ini.Parse, "; old\nx=1  ;", "; old\nx=1"))
	t.Run("ini hash", emptyLine(ini.Parse, "# old\r\n[x]\t# \t\r\n", "# old\r\n[x]\r\n"))
	t.Run("toml", emptyLine(toml.Parse, "# old\nx = 1  #\n", "# old\nx = 1\n"))
	t.Run("yaml", emptyLine(yaml.Parse, "a: 0\n# old\nx: 1  # \t\n", "a: 0\n# old\nx: 1\n"))
	t.Run("jsonc line", emptyLine(jsonc.Parse,
		"{\r\n  // old\r\n  \"x\": 1,  //\r\n  \"y\": 2\r\n}",
		"{\r\n  // old\r\n  \"x\": 1,\r\n  \"y\": 2\r\n}",
	))
	t.Run("jsonc block", emptyLine(jsonc.Parse,
		`{/* old */ "x": 1 /* */ , "y": 2}`,
		`{/* old */ "x": 1 , "y": 2}`,
	))
}

type lineCommentEditor interface {
	SetHeadComment(...string) error
	SetLineComment(string) error
	SetComments(intact.Comments) error
}

func emptyLine[D document[N], N lineCommentEditor](parse parser[D], src, cleared string) func(*testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		d, err := parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		x := d.At("x")
		if err := x.SetHeadComment("new"); err != nil {
			t.Fatal(err)
		}
		if got, want := text(t, d), strings.Replace(src, "old", "new", 1); got != want {
			t.Fatalf("head edit: got %q, want %q", got, want)
		}
		if err := x.SetLineComment(""); err != nil {
			t.Fatal(err)
		}
		if got, want := text(t, d), strings.Replace(cleared, "old", "new", 1); got != want {
			t.Fatalf("line clear: got %q, want %q", got, want)
		}

		// An explicit replacement clears the marker even if every body is unchanged.
		for _, head := range []string{"old", "new"} {
			d, err := parse([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if err := d.At("x").SetComments(intact.Comments{Head: []string{head}}); err != nil {
				t.Fatal(err)
			}
			if got, want := text(t, d), strings.Replace(cleared, "old", head, 1); got != want || !d.Modified() {
				t.Fatalf("replace: got %q (modified=%v), want %q", got, d.Modified(), want)
			}
		}
	}
}

func TestJSONCFootEditPreservesEmptyLineComment(t *testing.T) {
	t.Parallel()
	d, err := jsonc.Parse([]byte("{} //\n// old\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.At().SetFootComment("new"); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d); got != "{} //\n// new\n" {
		t.Fatalf("foot edit: got %q", got)
	}
}
