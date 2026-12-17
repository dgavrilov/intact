package intact_test

import (
	"io"
	"iter"

	"github.com/dgavrilov/intact"
)

// node and document describe the API that every format package has, so one
// test can run against all of them.
type node[N any] interface {
	At(path ...any) N
	Exists() bool
	Kind() intact.Kind
	Value() (any, error)
	AsString() (string, error)
	AsInt() (int64, error)
	Len() (int, error)
	Members() iter.Seq2[string, N]
	Elements() iter.Seq2[int, N]
	Set(value any) error
	Delete() error
	Rename(name string) error
	Insert(index int, value any) error
	Append(value any) error
}

type document[N any] interface {
	At(path ...any) N
	Bytes() ([]byte, error)
	WriteTo(w io.Writer) (int64, error)
	Modified() bool
	Edit(fn func(N) error) error
}

type parser[D any] func([]byte, ...intact.Option) (D, error)
