package documents

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func syntheticPDF(scan *image.Gray) []byte {
	content := "BT /F1 23 Tf 30 225 Td (Glukoza 95 mg/dl 70 - 99) Tj ET"
	resource := "/Font << /F1 5 0 R >>"
	object := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	if scan != nil {
		content = "q 600 0 0 300 0 0 cm /Scan Do Q"
		resource = "/XObject << /Scan 5 0 R >>"
		object = fmt.Sprintf("<< /Type /XObject /Subtype /Image /ColorSpace /DeviceGray /BitsPerComponent 8 /Width %d /Height %d /Length %d >>\nstream\n%s\nendstream", scan.Bounds().Dx(), scan.Bounds().Dy(), len(scan.Pix), scan.Pix)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 300] /Resources << " + resource + " >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content), object,
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	var xref strings.Builder
	xref.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i, obj := range objects {
		fmt.Fprintf(&xref, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	fmt.Fprintf(&pdf, "%strailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref.String(), pdf.Len())
	return pdf.Bytes()
}

func TestPreviewLimits(t *testing.T) {
	out := &limitedOutput{limit: 3}
	if _, err := out.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write([]byte("d")); err == nil {
		t.Fatal("oversized output accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := renderPage(ctx, syntheticPDF(nil), 1, false); err == nil {
		t.Fatal("canceled preview")
	}
}

func TestLocalReport(t *testing.T) {
	for _, tool := range []string{"prlimit", "pdfinfo", "pdftoppm", "pdftotext", "tesseract"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("run in the API image with local PDF tools")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if _, err := renderPage(ctx, []byte("%PDF-1.4\ninvalid"), 1, false); err == nil {
		t.Fatal("malformed PDF accepted")
	}
	pdf := syntheticPDF(nil)
	if _, err := renderPage(ctx, pdf, 2, false); err == nil {
		t.Fatal("nonexistent page rendered")
	}
	original, err := renderPage(ctx, pdf, 1, false)
	if err != nil || original.Pages != 1 || !strings.Contains(original.Text, "Glukoza") {
		t.Fatalf("text report: %v %q", err, original.Text)
	}
	img, err := png.Decode(bytes.NewReader(original.Image))
	if err != nil {
		t.Fatal(err)
	}
	gray := image.NewGray(img.Bounds())
	draw.Draw(gray, gray.Bounds(), img, image.Point{}, draw.Src)
	scan := syntheticPDF(gray)
	empty, err := renderPage(ctx, scan, 1, false)
	if err != nil || strings.TrimSpace(empty.Text) != "" || len(empty.Image) == 0 {
		t.Fatalf("scan: %v %q", err, empty.Text)
	}
	ocr, err := renderPage(ctx, scan, 1, true)
	if err != nil || !strings.Contains(ocr.Text, "Glukoza") {
		t.Fatalf("OCR: %v %q %q", err, ocr.Text, ocr.Warning)
	}
}
