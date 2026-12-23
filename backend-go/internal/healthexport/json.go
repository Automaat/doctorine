package healthexport

import (
	"io"
	"mime"
	"net/http"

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
