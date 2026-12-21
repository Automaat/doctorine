package healthexport

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

const maxBytes = 256 << 10

func readBody(w http.ResponseWriter, r *http.Request, limit int64) []byte {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || r.Header.Get("Content-Encoding") != "" {
		httputil.WriteDetailError(w, http.StatusUnsupportedMediaType, "Send uncompressed JSON")
		return nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		httputil.WriteDetailError(w, http.StatusRequestEntityTooLarge, "Reduce the batch size")
		return nil
	}
	return body
}

// encoding/json otherwise merges repeated keys, including split pressure pairs.
func validJSON(body []byte) bool {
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
			name = strings.ToLower(name)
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
