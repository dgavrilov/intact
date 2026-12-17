package intact_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
	"github.com/dgavrilov/intact/yaml"
)

func BenchmarkDocument(b *testing.B) {
	for _, size := range []int{16, 256} {
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			var j, y, t, i strings.Builder
			j.WriteString("{\n")
			for k := range size {
				fmt.Fprintf(&j, "  // Label\n  \"key%d\": \"alpha\", // note\n", k)
				fmt.Fprintf(&y, "# Label\nkey%d: alpha # note\n", k)
				fmt.Fprintf(&t, "# Label\nkey%d = \"alpha\" # note\n", k)
				fmt.Fprintf(&i, "; Label\nkey%d = alpha ; note\n", k)
			}
			j.WriteString("}\n")
			var keys [4]string
			for k := range keys {
				keys[k] = fmt.Sprintf("key%d", k*size/len(keys))
			}
			benchmarkFormat(b, "JSONC", jsonc.Parse, []byte(j.String()), keys)
			benchmarkFormat(b, "YAML", yaml.Parse, []byte(y.String()), keys)
			benchmarkFormat(b, "TOML", toml.Parse, []byte(t.String()), keys)
			benchmarkFormat(b, "INI", ini.Parse, []byte(i.String()), keys)
		})
	}
}

type benchmarkNode[N any] interface {
	node[N]
	Comments() (intact.Comments, error)
}

func benchmarkFormat[D document[N], N benchmarkNode[N]](b *testing.B, name string, parse parser[D], src []byte, keys [4]string) {
	b.Helper()
	b.Run(name+"/Parse", func(b *testing.B) {
		b.SetBytes(int64(len(src)))
		for b.Loop() {
			if _, err := parse(src); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run(name+"/Comments", func(b *testing.B) {
		d, err := parse(src)
		if err != nil {
			b.Fatal(err)
		}
		n := d.At(keys[2])
		for b.Loop() {
			if _, err := n.Comments(); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, op := range []string{"Set", "Set4", "Edit4"} {
		b.Run(name+"/"+op, func(b *testing.B) {
			d, err := parse(src)
			if err != nil {
				b.Fatal(err)
			}
			value, next := "bravo", "alpha"
			setFour := func(root N) error {
				for _, key := range keys {
					if setErr := root.At(key).Set(value); setErr != nil {
						return setErr
					}
				}
				return nil
			}
			for b.Loop() {
				switch op {
				case "Set":
					err = d.At(keys[2]).Set(value)
				case "Set4":
					err = setFour(d.At())
				case "Edit4":
					err = d.Edit(setFour)
				}
				if err != nil {
					b.Fatal(err)
				}
				value, next = next, value
			}
		})
	}
}
