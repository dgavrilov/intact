package ini

import (
	"strings"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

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
	if quote == 0 && !needsQuotes(text) {
		return text, nil
	}
	// Quotes are not escaped: a value reads back only if no inner quote closes it.
	for _, q := range []byte{quote, '"', '\''} {
		if q == 0 {
			continue
		}
		quoted := string(q) + text + string(q)
		if closingQuote([]byte(quoted), 0, len(quoted)) == len(quoted)-1 {
			return quoted, nil
		}
	}
	return "", intact.ErrUnsupported
}

func renderValue(src []byte, x *core.Item, val any) (string, error) {
	var q byte
	if x.Start < x.End && (src[x.Start] == '\'' || src[x.Start] == '"') {
		q = src[x.Start]
	}
	text, err := render(val, q)
	if err != nil {
		return "", err
	}
	if layoutOf(x).comment == x.End && q == 0 {
		text += " "
	}
	return text, nil
}
