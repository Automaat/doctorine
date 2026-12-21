package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

const (
	MaxReviewBytes = 16 << 20
	MaxReviewPages = 100
	maxTextBytes   = 128 << 10
)

var (
	previewSlot = make(chan struct{}, 1)
	pageCount   = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)
	errPreview  = errors.New("page unavailable")
)

type pagePreview struct {
	Pages   int    `json:"pages"`
	Image   []byte `json:"image"`
	Text    string `json:"text"`
	Warning string `json:"warning,omitempty"`
}

// Preview renders one page without storing intermediate images or text.
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id, ok := parseID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 || page > MaxReviewPages {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Choose a page from 1 to 100")
		return
	}
	doc, err := h.store.Get(r.Context(), id)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusNotFound, "Document unavailable")
		return
	}
	if doc.ContentType != "application/pdf" || doc.SizeBytes > MaxReviewBytes {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Review requires a PDF up to 16 MiB")
		return
	}
	select {
	case previewSlot <- struct{}{}:
		defer func() { <-previewSlot }()
	default:
		httputil.WriteDetailError(w, http.StatusTooManyRequests, "Another page is processing. Try again.")
		return
	}
	file, err := openUpload(h.uploadDir, doc.StorageName)
	if err != nil {
		httputil.WriteDetailError(w, http.StatusNotFound, "Document file unavailable")
		return
	}
	defer file.Close()
	pdf, err := io.ReadAll(io.LimitReader(file, MaxReviewBytes+1))
	if err != nil || int64(len(pdf)) != doc.SizeBytes || fmt.Sprintf("%x", sha256.Sum256(pdf)) != doc.SHA256Hex {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Cannot read original PDF")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	preview, err := renderPage(ctx, pdf, page, r.URL.Query().Get("ocr") == "1")
	if err != nil {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, "Page unavailable. Check the original PDF or enter results manually.")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, preview)
}

func renderPage(ctx context.Context, pdf []byte, page int, ocr bool) (pagePreview, error) {
	info, err := runTool(ctx, pdf, maxTextBytes, "pdfinfo", "-")
	if err != nil {
		return pagePreview{}, err
	}
	match := pageCount.FindSubmatch(info)
	if len(match) != 2 {
		return pagePreview{}, errPreview
	}
	pages, err := strconv.Atoi(string(match[1]))
	if err != nil || page < 1 || page > pages || pages > MaxReviewPages {
		return pagePreview{}, errPreview
	}
	n := strconv.Itoa(page)
	image, err := runTool(ctx, pdf, 6<<20, "pdftoppm", "-f", n, "-l", n, "-scale-to", "1800", "-singlefile", "-png", "-")
	if err != nil || !bytes.HasPrefix(image, []byte("\x89PNG\r\n\x1a\n")) {
		return pagePreview{}, errPreview
	}
	preview := pagePreview{Pages: pages, Image: image}
	var text []byte
	if ocr {
		text, err = runTool(ctx, image, maxTextBytes, "tesseract", "stdin", "stdout", "-l", "pol", "--psm", "6")
	} else {
		text, err = runTool(ctx, pdf, maxTextBytes, "pdftotext", "-f", n, "-l", n, "-layout", "-", "-")
	}
	if err != nil {
		preview.Warning = "Text extraction failed. Check the page and enter results manually."
	} else {
		preview.Text = string(text)
	}
	return preview, nil
}

type limitedOutput struct {
	buf   bytes.Buffer
	limit int
}

func (out *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > out.limit-out.buf.Len() {
		return 0, errPreview
	}
	return out.buf.Write(p)
}

func runTool(ctx context.Context, input []byte, limit int, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "prlimit", "--as=536870912", "--cpu=8", "--core=0", "--fsize=16777216", "--nofile=64", "--")
	cmd.Args = append(cmd.Args, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "OMP_THREAD_LIMIT=1"}
	cmd.Stdin = bytes.NewReader(input)
	out := &limitedOutput{limit: limit}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.buf.Bytes(), nil
}
