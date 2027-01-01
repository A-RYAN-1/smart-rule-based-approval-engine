package models

type Rule struct {
	ID          int64                  `json:"id"`
	RequestType string                 `json:"request_type"`
	Condition   map[string]interface{} `json:"condition"`
	Action      string                 `json:"action"`
	GradeID     int64                  `json:"grade_id"`
	GradeName   string                 `json:"grade_name,omitempty"` // filled when rules are listed, ignored on save
	Active      bool                   `json:"active"`
}
