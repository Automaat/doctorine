package supplements

type Supplement struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	Value     string     `json:"value"`
	Frequency string     `json:"frequency"`
	Notes     *string    `json:"notes"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
	History   []Revision `json:"history"`
}

type CreateParams struct {
	Name      string
	Value     string
	Frequency string
	Notes     *string
	Start     *Change
}

type Change struct {
	Correction  bool   `json:"correction"`
	Action      string `json:"action"`
	EffectiveOn string `json:"effective_on"`
	Plan        *Plan  `json:"plan"`
	ResultIDs   []int  `json:"result_ids"`
}

type Revision struct {
	Change
	Revision   int    `json:"revision"`
	RecordedAt string `json:"recorded_at"`
}

type Plan struct {
	Anchor     string      `json:"anchor"`
	Purpose    string      `json:"purpose"`
	Product    Quantity    `json:"product"`
	Components []Component `json:"components"`
	A          *Dose       `json:"a"`
	B          *Dose       `json:"b"`
}

// Empty strings mean unknown. Amounts on a plan are per serving.
type Quantity struct {
	Amount string `json:"amount"`
	Unit   string `json:"unit"`
}

type Component struct {
	Name      string `json:"name"`
	Elemental bool   `json:"elemental"`
	Quantity
}

type Dose struct {
	Servings string   `json:"servings"`
	Times    []string `json:"times"`
}

type Evidence struct {
	ID            int    `json:"id"`
	ExaminationID int    `json:"examination_id"`
	ExamDate      string `json:"exam_date"`
	TestKey       string `json:"test_key"`
	Name          string `json:"name"`
}
