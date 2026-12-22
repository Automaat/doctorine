package examinations

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/documents"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

var (
	ErrDuplicateResult = errors.New("report result already imported")
	ErrInvalidReport   = errors.New("invalid report")
)

type reviewedResult struct {
	Name      string  `json:"name"`
	TestKey   string  `json:"test_key"`
	Unit      *string `json:"unit"`
	Value     string  `json:"value"`
	Reference string  `json:"reference"`
	Page      int     `json:"page"`
	Confirmed bool    `json:"confirmed"`
}

type reportRequest struct {
	ExamDate string           `json:"exam_date"`
	SHA256   string           `json:"sha256_hex"`
	Results  []reviewedResult `json:"results"`
}

// ConfirmReport is the only write step of a PDF review.
func (h *Handler) ConfirmReport(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req reportRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	params, detail := validateReport(id, req)
	if detail != "" {
		httputil.WriteDetailError(w, http.StatusUnprocessableEntity, detail)
		return
	}
	h.save(w, r, params)
}

func validateReport(id int, req reportRequest) (CreateParams, string) {
	if len(req.Results) == 0 || len(req.Results) > 300 || len(req.SHA256) != 64 {
		return CreateParams{}, "Select 1–300 results from a PDF"
	}
	create := createRequest{Title: "Laboratory report", Category: "laboratory", ExamDate: req.ExamDate}
	for _, row := range req.Results {
		if !row.Confirmed || row.Page < 1 || row.Page > documents.MaxReviewPages {
			return CreateParams{}, "Confirm each result and its source page"
		}
		if utf8.RuneCountInString(row.Name) > 200 || (row.Unit != nil && utf8.RuneCountInString(*row.Unit) > 80) ||
			utf8.RuneCountInString(row.Value) > 120 || utf8.RuneCountInString(row.Reference) > 120 {
			return CreateParams{}, "Result field is too long"
		}
		result, ok := row.measurement()
		if !ok {
			return CreateParams{}, "Check numeric values and reference ranges"
		}
		create.Results = append(create.Results, result)
	}
	params, detail := validateCreate(create)
	if detail != "" {
		return CreateParams{}, detail
	}
	for i := range params.Results {
		params.Results[i].SourceDocumentID = &id
		params.Results[i].SourceExamDate = &params.ExamDate
		params.Results[i].SourceSHA256 = &req.SHA256
		params.Results[i].SourcePage = &req.Results[i].Page
		params.Results[i].SourceReference = cleanOptional(&req.Results[i].Reference)
	}
	return params, ""
}

var (
	reportNumber   = regexp.MustCompile(`^(<=|>=|<|>|≤|≥)?\s*(-?\d+(?:[.,]\d+)?)$`)
	reportInterval = regexp.MustCompile(`^(-?\d+(?:[.,]\d+)?)\s*[-–—]\s*(-?\d+(?:[.,]\d+)?)$`)
)

func decimal(raw string) float64 {
	// Input is restricted to 120 decimal characters by validateReport and the matchers.
	value, _ := strconv.ParseFloat(strings.Replace(raw, ",", ".", 1), 64)
	return value
}

func (row reviewedResult) measurement() (resultRequest, bool) {
	match := reportNumber.FindStringSubmatch(strings.TrimSpace(row.Value))
	if match == nil {
		return resultRequest{}, false
	}
	prefix := strings.NewReplacer("≤", "<=", "≥", ">=").Replace(match[1])
	result := resultRequest{Name: row.Name, TestKey: row.TestKey, Unit: row.Unit, ValueText: &row.Value, ValueNumeric: new(decimal(match[2])), ValuePrefix: &prefix}
	ref := strings.TrimSpace(row.Reference)
	if ref == "" {
		return result, true
	}
	if bounds := reportInterval.FindStringSubmatch(ref); bounds != nil {
		low, high := decimal(bounds[1]), decimal(bounds[2])
		result.ReferenceMin = &low
		result.ReferenceMax = &high
		return result, low <= high
	}
	bound := reportNumber.FindStringSubmatch(ref)
	if bound == nil || bound[1] == "" {
		return resultRequest{}, false
	}
	value := decimal(bound[2])
	switch bound[1] {
	case "<", "<=", "≤":
		result.ReferenceMax = &value
	default:
		result.ReferenceMin = &value
	}
	return result, true
}

// A qualified value is a bound. Flag it only if the entire interval is out of range.
func reportFlag(row ResultParams) *string {
	if row.ValueNumeric == nil || row.SourceReference == nil {
		return nil
	}
	value, reference := *row.ValueNumeric, *row.SourceReference
	prefix := ""
	if row.ValuePrefix != nil {
		prefix = *row.ValuePrefix
	}
	if lower := row.ReferenceMin; lower != nil && !strings.HasPrefix(prefix, ">") {
		strict := strings.HasPrefix(reference, ">") && !strings.HasPrefix(reference, ">=")
		if value < *lower || (value == *lower && (strict || prefix == "<")) {
			return new("L")
		}
	}
	if upper := row.ReferenceMax; upper != nil && !strings.HasPrefix(prefix, "<") {
		strict := strings.HasPrefix(reference, "<") && !strings.HasPrefix(reference, "<=")
		if value > *upper || (value == *upper && (strict || prefix == ">")) {
			return new("H")
		}
	}
	return nil
}

func lockReport(ctx context.Context, tx pgx.Tx, row ResultParams) error {
	var id int
	err := tx.QueryRow(ctx, `SELECT id FROM documents WHERE id=$1 AND sha256_hex=$2
 AND content_type='application/pdf' AND size_bytes<=$3 AND owner_id=$4 FOR SHARE`,
		row.SourceDocumentID, row.SourceSHA256, documents.MaxReviewBytes, auth.OwnerID(ctx)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidReport
	}
	return err
}
