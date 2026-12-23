package httputil

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidUploadJSON rejects duplicates, nulls and excessively nested payloads.
// encoding/json otherwise merges repeated keys, including split pressure pairs.
func ValidUploadJSON(body []byte) bool {
	if !utf8.Valid(body) || !json.Valid(body) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	return validValue(dec, 0)
}

func validValue(dec *json.Decoder, depth int) bool {
	token, err := dec.Token()
	if depth > 8 || err != nil || token == nil {
		return false
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return true
	}
	keys := map[string]bool{}
	for dec.More() {
		if token == json.Delim('{') {
			key, err := dec.Token()
			name, ok := key.(string)
			name = strings.Map(foldKeyRune, name)
			if err != nil || !ok || keys[name] {
				return false
			}
			keys[name] = true
		}
		if !validValue(dec, depth+1) {
			return false
		}
	}
	_, err = dec.Token()
	return err == nil
}

// Match encoding/json's case-insensitive field lookup, including ſ and S.
func foldKeyRune(r rune) rune {
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}
