package toml_test

import (
	"errors"
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func Example() {
	src := []byte("# Server settings\n[server]\nport = 8080 # default\nhost = 'localhost'\n")

	doc, err := toml.Parse(src)
	if err != nil {
		panic(err)
	}

	port, _ := doc.At("server", "port").AsInt()
	fmt.Println("port:", port)

	err = doc.Edit(func(root toml.Node) error {
		if setErr := root.At("server", "port").Set(9090); setErr != nil {
			return setErr
		}
		return root.At("server", "debug").Set(true)
	})
	if err != nil {
		panic(err)
	}

	err = doc.At("missing", "key").Set(1)
	fmt.Println("missing parent:", errors.Is(err, intact.ErrNotFound))

	out, _ := doc.Bytes()
	fmt.Print(string(out))
	// Output:
	// port: 8080
	// missing parent: true
	// # Server settings
	// [server]
	// port = 9090 # default
	// host = 'localhost'
	// debug = true
}
