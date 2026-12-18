package core

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/dgavrilov/intact"
)

func normalizeNumber(n json.Number) (any, error) {
	token := []byte(n)
	// json.Valid accepts surrounding whitespace and non-number values too.
	if len(token) == 0 || len(bytes.TrimSpace(token)) != len(token) ||
		token[0] != '-' && (token[0] < '0' || token[0] > '9') || !json.Valid(token) {
		return nil, intact.ErrTypeMismatch
	}
	_, v := ParseNumber(token)
	return v, nil
}

// ParseNumber converts a valid JSON number, retaining the token outside the
// range of int64 or float64.
func ParseNumber(token []byte) (intact.Kind, any) {
	if !bytes.ContainsAny(token, ".eE") {
		i, err := strconv.ParseInt(string(token), 10, 64)
		if err != nil {
			return intact.Integer, json.Number(token)
		}
		return intact.Integer, i
	}
	f, err := strconv.ParseFloat(string(token), 64)
	if err != nil || f == 0 && nonzeroMantissa(token) {
		return intact.Float, json.Number(token)
	}
	return intact.Float, f
}

// ParseFloat silently rounds sufficiently small nonzero values to zero.
func nonzeroMantissa(token []byte) bool {
	for _, c := range token {
		if c == 'e' || c == 'E' {
			break
		}
		if c >= '1' && c <= '9' {
			return true
		}
	}
	return false
}
