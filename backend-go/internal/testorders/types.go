package testorders

import "time"

// Order statuses.
const (
	StatusRequested = "requested"
	StatusCompleted = "completed"
	StatusCanceled  = "canceled"
)

// Order is a lab test request, typically created by the coach, that the user
// fulfills by getting bloodwork and entering results.
type Order struct {
	SupplementID       *int        `json:"supplement_id,omitempty"`
	SupplementRevision *int        `json:"supplement_revision,omitempty"`
	SupplementDigest   bool        `json:"supplement_digest,omitempty"`
	Requirements       [][]string  `json:"requirements"`
	CadenceMonths      int         `json:"cadence_months"`
	ManualOnly         bool        `json:"manual_only"`
	Preparation        string      `json:"preparation"`
	DateSource         string      `json:"date_source"`
	PreviousID         *int        `json:"previous_id"`
	CompletedOn        *string     `json:"completed_on"`
	EvidenceIDs        []int       `json:"evidence_ids"`
	Revision           int         `json:"revision"`
	Today              string      `json:"today"`
	Candidates         []Candidate `json:"candidates"`
	ID                 int         `json:"id"`
	Source             string      `json:"source"`
	TestKeys           []string    `json:"test_keys"`
	Reason             *string     `json:"reason"`
	Status             string      `json:"status"`
	RequestedOn        string      `json:"requested_on"`
	DueOn              *string     `json:"due_on"`
	ExaminationID      *int        `json:"examination_id"`
	Notes              *string     `json:"notes"`
	CreatedAt          string      `json:"created_at"`
	UpdatedAt          string      `json:"updated_at"`
}

// CreateParams is a validated create request.
type CreateParams struct {
	StartsOn      *time.Time `json:"starts_on"`
	Requirements  [][]string `json:"requirements"`
	CadenceMonths int        `json:"cadence_months"`
	ManualOnly    bool       `json:"manual_only"`
	Preparation   string     `json:"preparation"`
	RequestKey    *string    `json:"request_key"`
	Source        string     `json:"source"`
	TestKeys      []string   `json:"test_keys"`
	Reason        *string    `json:"reason"`
	DueOn         *time.Time `json:"due_on"`
	Notes         *string    `json:"notes"`
}

// UpdateParams is a validated PATCH request; nil fields are left unchanged.
type UpdateParams struct {
	review        bool
	digest        *bool
	Revision      *int
	Plan          *CreateParams
	DeferUntil    *time.Time
	EvidenceIDs   []int
	CompletedOn   *time.Time
	Status        *string
	ExaminationID *int
	Notes         *string
}
