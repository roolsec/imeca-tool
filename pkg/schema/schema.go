// Package schema defines the domain models and data transfer objects for the IMECA application.
package schema

import (
	"time"
)

// Expert represents a security expert with an associated competency weight.
type Expert struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// Attacker represents a threat actor or attacker profile.
type Attacker struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Target represents a target scenario or victim environment scope.
type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// IntrusionMode represents a specific attack vector or intrusion method.
type IntrusionMode struct {
	ID            string                        `json:"id"`
	Name          string                        `json:"name"`
	Probabilities map[string]map[string]float64 `json:"probabilities"` // AttackerID -> ExpertID -> Score
}

// Effect represents a negative consequence or impact event.
type Effect struct {
	ID         string                        `json:"id"`
	Name       string                        `json:"name"`
	Severities map[string]map[string]float64 `json:"severities"` // TargetID -> ExpertID -> Score
}

// IntrusionEffectMapping represents a link between an IntrusionMode and an Effect.
type IntrusionEffectMapping struct {
	ID              string `json:"id"`
	IntrusionModeID string `json:"intrusion_mode_id"`
	EffectID        string `json:"effect_id"`
}

// ModeEffect represents a paired intrusion mode and effect scenario.
type ModeEffect struct {
	ID                  string                        `json:"id"`
	ModeName            string                        `json:"mode_name"`
	EffectName          string                        `json:"effect_name"`
	IntrusionModeID     string                        `json:"intrusion_mode_id,omitempty"`
	EffectID            string                        `json:"effect_id,omitempty"`
	GlobalProbabilities map[string]map[string]float64 `json:"global_probabilities"` // TargetID -> ExpertID -> Score
	Severities          map[string]map[string]float64 `json:"severities"`           // TargetID -> ExpertID -> Score
}

// Countermeasure represents a security control safeguard.
type Countermeasure struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CountermeasureIntrusionMapping links a countermeasure to an intrusion mode to reduce probability (P).
type CountermeasureIntrusionMapping struct {
	ID                string                        `json:"id"`
	CountermeasureID  string                        `json:"countermeasure_id"`
	IntrusionModeID   string                        `json:"intrusion_mode_id"`
	PostProbabilities map[string]map[string]float64 `json:"post_probabilities"` // AttackerID -> ExpertID -> Score
}

// CountermeasureEffectMapping links a countermeasure to an effect to reduce severity (S).
type CountermeasureEffectMapping struct {
	ID               string                        `json:"id"`
	CountermeasureID string                        `json:"countermeasure_id"`
	EffectID         string                        `json:"effect_id"`
	PostSeverities   map[string]map[string]float64 `json:"post_severities"` // TargetID -> ExpertID -> Score
}

// Project represents an IMECA project data model.
type Project struct {
	ID                              string                           `json:"id"`
	Name                            string                           `json:"name"`
	MaxScale                        float64                          `json:"max_scale"`
	MatrixSize                      int                              `json:"matrix_size"`
	Experts                         []Expert                         `json:"experts"`
	Attackers                       []Attacker                       `json:"attackers"`
	Targets                         []Target                         `json:"targets"`
	IntrusionModes                  []IntrusionMode                  `json:"intrusion_modes"`
	Effects                         []Effect                         `json:"effects"`
	IntrusionEffectMappings         []IntrusionEffectMapping         `json:"intrusion_effect_mappings"`
	Countermeasures                 []Countermeasure                 `json:"countermeasures"`
	CountermeasureIntrusionMappings []CountermeasureIntrusionMapping `json:"countermeasure_intrusion_mappings"`
	CountermeasureEffectMappings    []CountermeasureEffectMapping    `json:"countermeasure_effect_mappings"`
	CreatedAt                       time.Time                        `json:"created_at"`
	UpdatedAt                       time.Time                        `json:"updated_at"`
}

// MatrixResult contains computed scores for a mode-effect, attacker, and target combination.
type MatrixResult struct {
	Number               string  `json:"number,omitempty"`
	ModeEffectID         string  `json:"mode_effect_id"`
	ModeName             string  `json:"mode_name"`
	Effect               string  `json:"effect"`
	Countermeasure       string  `json:"countermeasure,omitempty"`
	ModeCountermeasure   string  `json:"mode_countermeasure,omitempty"`
	EffectCountermeasure string  `json:"effect_countermeasure,omitempty"`
	AttackerID           string  `json:"attacker_id"`
	AttackerName         string  `json:"attacker_name"`
	TargetID             string  `json:"target_id"`
	TargetName           string  `json:"target_name"`
	Probability          float64 `json:"probability"`
	Severity             float64 `json:"severity"`
	CriticalityScore     float64 `json:"criticality_score"`
	GridRow              int     `json:"grid_row"`
	GridCol              int     `json:"grid_col"`
}

// MatrixCell represents a cell in the criticality matrix.
type MatrixCell struct {
	Row        int      `json:"row"`
	Col        int      `json:"col"`
	HexBgColor string   `json:"hex_bg_color,omitempty"`
	PreItems   []string `json:"pre_items"`
	PostItems  []string `json:"post_items"`
}

// MatrixGrid represents the full z x z criticality matrix grid layout.
type MatrixGrid struct {
	Size  int            `json:"size"`
	Cells [][]MatrixCell `json:"cells"`
}

// MatrixMergeRange defines a merged cell rectangle (0-indexed coordinates).
type MatrixMergeRange struct {
	StartRow int `json:"start_row"`
	StartCol int `json:"start_col"`
	EndRow   int `json:"end_row"`
	EndCol   int `json:"end_col"`
}

// MatrixExportCell defines a single rendered table cell for export.
type MatrixExportCell struct {
	Text       string `json:"text"`
	IsHeader   bool   `json:"is_header"`
	BgColorHex string `json:"bg_color_hex"`
	RowSpan    int    `json:"row_span"`
	ColSpan    int    `json:"col_span"`
}

// MatrixLegendItem defines a single threat mapping legend entry.
type MatrixLegendItem struct {
	Number      string  `json:"number"`
	Label       string  `json:"label"`
	Probability float64 `json:"probability"`
	Severity    float64 `json:"severity"`
}

// MatrixExportTable represents a fully prepared criticality matrix table ready for report exporters.
type MatrixExportTable struct {
	WithCM              bool                 `json:"with_cm"`
	BlockTitle          string               `json:"block_title"`
	Title               string               `json:"title"`
	LegendFormat        string               `json:"legend_format"`
	Legend              []MatrixLegendItem   `json:"legend"`
	ZeroCriticalityNums []string             `json:"zero_criticality_nums"`
	ZeroCriticalityNote string               `json:"zero_criticality_note,omitempty"`
	TotalRows           int                  `json:"total_rows"`
	TotalCols           int                  `json:"total_cols"`
	MergedRanges        []MatrixMergeRange   `json:"merged_ranges"`
	Cells               [][]MatrixExportCell `json:"cells"`
}

// ScoreCell represents an expert or aggregated evaluation cell with valid flag and pre-formatted string.
type ScoreCell struct {
	Value     float64 `json:"value"`
	Valid     bool    `json:"valid"`
	Formatted string  `json:"formatted"`
}

// AssessmentTableRow represents a single row in an assessment table.
type AssessmentTableRow struct {
	Name           string      `json:"name"`
	Countermeasure string      `json:"countermeasure,omitempty"`
	PerExpert      []ScoreCell `json:"per_expert"`
	Average        ScoreCell   `json:"average"`
}

// AssessmentTable represents a single assessment matrix table.
type AssessmentTable struct {
	Title                string               `json:"title"`
	ItemHeaderKey        string               `json:"item_header_key"`
	ItemHeader           string               `json:"item_header,omitempty"`
	CountermeasureHeader string               `json:"countermeasure_header,omitempty"`
	ScoreHeader          string               `json:"score_header,omitempty"`
	AverageHeader        string               `json:"average_header,omitempty"`
	AttackerName         string               `json:"attacker_name"`
	TargetName           string               `json:"target_name"`
	IsProb               bool                 `json:"is_prob"`
	WithCM               bool                 `json:"with_cm"`
	Rows                 []AssessmentTableRow `json:"rows"`
}

// AssessmentTableViewSet encapsulates all calculated tables and analytical notices for presentation.
type AssessmentTableViewSet struct {
	Tables                  []AssessmentTable `json:"tables"`
	Notices                 []string          `json:"notices"`
	RequiresCountermeasures bool              `json:"requires_countermeasures"`
	RequiresIntrusionModes  bool              `json:"requires_intrusion_modes"`
	RequiresEffects         bool              `json:"requires_effects"`
	HasCountermeasures      bool              `json:"has_countermeasures"`
}

// ExportOption represents a registered exporter format option.
type ExportOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}
