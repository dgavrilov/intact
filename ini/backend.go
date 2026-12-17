package ini

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func ending(src []byte, r row) string {
	if r.next > r.end {
		return string(src[r.end:r.next])
	}
	i := bytes.LastIndexByte(src[:r.start], '\n')
	if i < 0 {
		i = bytes.IndexByte(src, '\n')
	}
	if i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}
func insert(src []byte, pos int, text, eol string) []byte {
	if pos > 0 && src[pos-1] != '\n' {
		text = eol + text
	} else if len(src) > 0 {
		text += eol
	}
	return core.Splice(src, pos, pos, []byte(text))
}

// needsQuotes reports whether a bare value would read back differently: outer
// blanks are trimmed, a leading quote starts a quoted value, and a comment
// marker at the start or after a blank starts a comment.
func needsQuotes(text string) bool {
	if strings.Trim(text, " \t") != text || strings.ContainsAny(text[:min(1, len(text))], "\"'#;") {
		return true
	}
	for _, marker := range []string{" ;", " #", "\t;", "\t#"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func render(val any, quote byte) (string, error) {
	text, ok := val.(string)
	if !ok {
		return "", intact.ErrTypeMismatch
	}
	if strings.ContainsAny(text, "\n\r\x00") {
		return "", intact.ErrUnsupported
	}
	if quote == 0 && needsQuotes(text) {
		quote = '"'
	}
	if quote == 0 {
		return text, nil
	}
	q := string(quote)
	return q + strings.ReplaceAll(text, q, q+q) + q, nil
}
func setValue(src []byte, x *core.Item, val any) ([]byte, error) {
	var q byte
	if x.Start < x.End && (src[x.Start] == '\'' || src[x.Start] == '"') {
		q = src[x.Start]
	}
	text, err := render(val, q)
	if err != nil {
		return nil, err
	}
	if layoutOf(x).comment == x.End && q == 0 {
		text += " "
	}
	return core.Splice(src, x.Start, x.End, []byte(text)), nil
}
func addValue(src []byte, parent *core.Item, key string, v any) ([]byte, error) {
	if !validKey(key, false) {
		return nil, intact.ErrInvalidPath
	}
	text, err := render(v, 0)
	if err != nil {
		return nil, err
	}
	l := layoutOf(parent)
	prefix, sep := "", "="
	for _, x := range slices.Backward(parent.Children) {
		if x.Kind == intact.String {
			l = layoutOf(x)
			prefix = string(src[l.start:l.keyStart])
			sep = string(src[l.keyEnd:x.Start])
			break
		}
	}
	return insert(src, layoutOf(parent).last, prefix+key+sep+text, ending(src, l.row)), nil
}
func addSection(src []byte, key string, fields map[string]any) ([]byte, error) {
	if !validKey(key, true) {
		return nil, intact.ErrInvalidPath
	}
	eol := ending(src, row{start: len(src)})
	var block strings.Builder
	block.WriteByte('[')
	block.WriteString(key)
	block.WriteByte(']')
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if !validKey(name, false) {
			return nil, intact.ErrInvalidPath
		}
		text, err := render(fields[name], 0)
		if err != nil {
			return nil, err
		}
		block.WriteString(eol)
		block.WriteString(name)
		block.WriteByte('=')
		block.WriteString(text)
	}
	// Do not turn the previous section's footer into the new header's head.
	end := len(src)
	if end > 0 && src[end-1] == '\n' {
		end--
	}
	start := bytes.LastIndexByte(src[:end], '\n') + 1
	if i := skip(src, start, end); i < end && marker(src[i]) {
		return insert(src, len(src), eol+block.String(), eol), nil
	}
	return insert(src, len(src), block.String(), eol), nil
}

// Update fields individually so that surviving keys retain their source layout.
func replaceObject(src []byte, section *core.Item, path []any, fields map[string]any) ([]byte, error) {
	var err error
	// Go from the end so that earlier offsets stay valid.
	for index, key := range slices.Backward(section.Keys) {
		src, err = replaceField(src, section.Children[index], key, fields)
		if err != nil {
			return nil, err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if slices.Contains(section.Keys, key) {
			continue
		}
		src, err = addField(src, path, key, fields[key])
		if err != nil {
			return nil, err
		}
	}
	return src, nil
}

// Delete, replace, or keep an existing field.
func replaceField(src []byte, old *core.Item, key string, fields map[string]any) ([]byte, error) {
	v, keep := fields[key]
	switch {
	case !keep:
		l := layoutOf(old)
		return core.Splice(src, l.first(), l.limit(), nil), nil
	case old.Kind == intact.Object:
		child, ok := v.(map[string]any)
		if !ok {
			return nil, intact.ErrTypeMismatch
		}
		return replaceObject(src, old, []any{key}, child)
	case v != old.Scalar:
		return setValue(src, old, v)
	}
	return src, nil
}

// Parse the current source again because earlier additions move offsets.
func addField(src []byte, path []any, key string, v any) ([]byte, error) {
	root, err := backend{}.Parse(src)
	if err != nil {
		return nil, err
	}
	parent := root
	if len(path) > 0 {
		idx := slices.Index(root.Keys, path[0].(string))
		if idx < 0 {
			return nil, intact.ErrNotFound
		}
		parent = root.Children[idx]
	}
	if child, ok := v.(map[string]any); ok && parent == root {
		return addSection(src, key, child)
	}
	return addValue(src, parent, key, v)
}

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	x := c.Target
	switch c.Op {
	case core.OpComments:
		return changeComments(src, root, x, c.Comments)
	case core.OpRename:
		if !validKey(c.Name, x.Kind == intact.Object) {
			return nil, intact.ErrInvalidPath
		}
		l := layoutOf(x)
		return core.Splice(src, l.keyStart, l.keyEnd, []byte(c.Name)), nil
	case core.OpDelete:
		l := layoutOf(x)
		return core.Splice(src, l.first(), l.limit(), nil), nil
	case core.OpSet:
		if x != nil {
			if x.Kind == intact.Object {
				fields, ok := c.Value.(map[string]any)
				if !ok {
					return nil, intact.ErrTypeMismatch
				}
				return replaceObject(src, x, c.Path, fields)
			}
			return setValue(src, x, c.Value)
		}
		key := c.Path[len(c.Path)-1].(string)
		if fields, ok := c.Value.(map[string]any); ok && c.Parent == root {
			return addSection(src, key, fields)
		}
		return addValue(src, c.Parent, key, c.Value)
	}
	return nil, intact.ErrUnsupported
}
