// Package export provides document generation capabilities across modular format exporters.
package export

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"imeca/pkg/engine"
	"imeca/pkg/lang"
	"imeca/pkg/repository"
	"imeca/pkg/schema"
)

const (
	resultsDir = "results"

	defaultProjectName = "Project"

	reportCodeMCPre        = "MC_Pre"
	reportCodeMCPost       = "MC_Post"
	reportCodeOPAPre       = "OPA_Pre"
	reportCodeOPAPost      = "OPA_Post"
	reportCodeCSAPre       = "CSA_Pre"
	reportCodeCSAPost      = "CSA_Post"
	reportCodeConsolidated = "Consolidated_Report"

	// TargetFull designates the full consolidated report export target.
	TargetFull = "full"
	// TargetMatrix designates the criticality matrix export target.
	TargetMatrix = "matrix"
	// TargetMode designates the intrusion mode assessment export target.
	TargetMode = "mode"
	// TargetEffect designates the effect severity assessment export target.
	TargetEffect = "effect"
)

var (
	// ErrInvalidExportSelection indicates an unrecognized export target or format selection.
	ErrInvalidExportSelection = errors.New("invalid export selection")

	registryMu sync.RWMutex
	registry   []exporter
)

func isValidExtension(ext string) bool {
	if ext == "" {
		return false
	}
	for _, r := range ext {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func register(exp exporter) {
	if exp == nil || !isValidExtension(exp.Extension()) {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry = append(registry, exp)
}

// ReportSection represents a single section within a consolidated or unified document.
type ReportSection struct {
	Title      string
	SheetName  string
	Assessment *schema.AssessmentTableViewSet
	Matrices   []schema.MatrixExportTable
}

// ReportDocument defines the content specification for generating a document.
type ReportDocument struct {
	ReportCode     string
	ProjectHeader  string
	AppName        string
	Title          string
	IsConsolidated bool
	Experts        []schema.Expert
	ExpertsLabel   string
	WeightLabel    string
	NoDataNotice   string
	Sections       []ReportSection
}

// RepositoryProvider supplies the project repository for document generation.
type RepositoryProvider interface {
	Repository() repository.ProjectRepository
}

// ExportEngine manages exporting IMECA results to disk artifacts across registered format modules.
type ExportEngine struct {
	eng  engine.Engine
	repo repository.ProjectRepository
	lang *lang.Manager
}

// New constructs a new ExportEngine instance using a RepositoryProvider.
func New(eng engine.Engine, rp RepositoryProvider) (*ExportEngine, error) {
	langMgr, errLang := lang.NewManager("en")
	if errLang != nil {
		return nil, errLang
	}
	return &ExportEngine{
		eng:  eng,
		repo: rp.Repository(),
		lang: langMgr,
	}, nil
}

// GetExportOptions queries all registered exporters dynamically for their key and display name.
func (e *ExportEngine) GetExportOptions() []schema.ExportOption {
	registryMu.RLock()
	defer registryMu.RUnlock()

	opts := make([]schema.ExportOption, 0, len(registry))
	for i, exp := range registry {
		opts = append(opts, schema.ExportOption{
			Key:   strconv.Itoa(i + 1),
			Label: exp.Extension(),
		})
	}
	return opts
}

func (e *ExportEngine) getExporterByKey(key string) (exporter, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()

	idx, err := strconv.Atoi(key)
	if err != nil || idx < 1 || idx > len(registry) {
		return nil, ErrInvalidExportSelection
	}
	return registry[idx-1], nil
}

func (e *ExportEngine) buildDocument(ctx context.Context, proj *schema.Project, target string, withCM bool) (ReportDocument, error) {
	switch target {
	case TargetFull:
		return e.buildConsolidatedDocument(ctx, proj)
	case TargetMatrix:
		return e.buildMatrixDocument(ctx, proj, withCM)
	case TargetMode:
		return e.buildAssessmentDocument(ctx, proj, withCM, true)
	case TargetEffect:
		return e.buildAssessmentDocument(ctx, proj, withCM, false)
	default:
		return ReportDocument{}, ErrInvalidExportSelection
	}
}

// BuildDocument constructs a complete ReportDocument for the given target and parameters.
func (e *ExportEngine) BuildDocument(ctx context.Context, projID, target string, withCM bool) (ReportDocument, error) {
	proj, errProj := e.repo.GetProject(ctx, projID)
	if errProj != nil {
		return ReportDocument{}, errProj
	}
	return e.buildDocument(ctx, proj, target, withCM)
}

// Export generates a report artifact according to the requested target and parameters.
func (e *ExportEngine) Export(ctx context.Context, projID, formatKey, target string, withCM bool) (string, error) {
	exp, errExp := e.getExporterByKey(formatKey)
	if errExp != nil {
		return "", errExp
	}
	proj, errProj := e.repo.GetProject(ctx, projID)
	if errProj != nil {
		return "", errProj
	}

	doc, errDoc := e.buildDocument(ctx, proj, target, withCM)
	if errDoc != nil {
		return "", errDoc
	}

	return exp.Export(ctx, proj, doc)
}

func (e *ExportEngine) buildMatrixDocument(ctx context.Context, proj *schema.Project, withCM bool) (ReportDocument, error) {
	matrices, errMat := e.buildMatrixExportTables(ctx, proj, withCM)
	if errMat != nil {
		return ReportDocument{}, errMat
	}
	prep := e.lang.T("without")
	repCode := reportCodeMCPre
	if withCM {
		prep = e.lang.T("with")
		repCode = reportCodeMCPost
	}
	title := fmt.Sprintf("%s %s %s", e.lang.T("criticality_matrix"), prep, e.lang.T("countermeasures"))
	return ReportDocument{
		ReportCode:    repCode,
		ProjectHeader: fmt.Sprintf("%s: %s", e.lang.T("project"), proj.Name),
		AppName:       e.lang.T("app_name"),
		Title:         title,
		Sections:      []ReportSection{{Title: title, Matrices: matrices}},
	}, nil
}

func (e *ExportEngine) buildAssessmentDocument(ctx context.Context, proj *schema.Project, withCM, isProb bool) (ReportDocument, error) {
	viewSet, errView := e.buildPreparedAssessmentViewSet(ctx, proj, withCM, isProb)
	if errView != nil {
		return ReportDocument{}, errView
	}
	prep := e.lang.T("without")
	if withCM {
		prep = e.lang.T("with")
	}
	metric := e.lang.T("occurrence_probability")
	repCode := reportCodeOPAPre
	if isProb {
		if withCM {
			repCode = reportCodeOPAPost
		}
	} else {
		metric = e.lang.T("consequence_severity")
		repCode = reportCodeCSAPre
		if withCM {
			repCode = reportCodeCSAPost
		}
	}
	title := fmt.Sprintf("%s %s %s", metric, prep, e.lang.T("countermeasures"))
	return ReportDocument{
		ReportCode:    repCode,
		ProjectHeader: fmt.Sprintf("%s: %s", e.lang.T("project"), proj.Name),
		AppName:       e.lang.T("app_name"),
		Title:         title,
		Experts:       proj.Experts,
		ExpertsLabel:  e.lang.T("experts"),
		WeightLabel:   e.lang.T("weight"),
		Sections:      []ReportSection{{Title: title, Assessment: viewSet}},
	}, nil
}

// BuildMatrixExportTables constructs fully prepared criticality matrix tables for export grouped per Attacker and Target pair.
func (e *ExportEngine) BuildMatrixExportTables(ctx context.Context, projID string, withCM bool) ([]schema.MatrixExportTable, error) {
	proj, errProj := e.repo.GetProject(ctx, projID)
	if errProj != nil {
		return nil, errProj
	}
	return e.buildMatrixExportTables(ctx, proj, withCM)
}

func (e *ExportEngine) generateMatrixTables(proj *schema.Project, results []schema.MatrixResult, withCM bool) []schema.MatrixExportTable {
	if len(results) == 0 {
		return nil
	}
	z := proj.MatrixSize
	if z <= 0 {
		z = 3
	}

	tables := make([]schema.MatrixExportTable, 0, len(proj.Attackers)*len(proj.Targets))
	showAttacker := len(proj.Attackers) > 1
	showTarget := len(proj.Targets) > 1

	blockTitlePrefix := capitalizeFirst(e.lang.T("without"))
	if withCM {
		blockTitlePrefix = capitalizeFirst(e.lang.T("with"))
	}
	blockTitle := fmt.Sprintf("%s %s", blockTitlePrefix, e.lang.T("countermeasures"))

	for _, atk := range proj.Attackers {
		for _, tgt := range proj.Targets {
			filtered := make([]schema.MatrixResult, 0, len(results))
			for _, r := range results {
				if (r.AttackerName == atk.Name || r.AttackerName == "") && r.TargetName == tgt.Name {
					filtered = append(filtered, r)
				}
			}
			if len(filtered) > 0 {
				title := e.buildMatrixTitle(atk.Name, tgt.Name, showAttacker, showTarget, withCM)
				if tbl := e.buildMatrixTable(title, filtered, z, withCM); tbl != nil {
					tbl.BlockTitle = blockTitle
					tables = append(tables, *tbl)
				}
			}
		}
	}
	return tables
}

func (e *ExportEngine) buildMatrixExportTables(ctx context.Context, proj *schema.Project, withCM bool) ([]schema.MatrixExportTable, error) {
	results, err := e.eng.CalculateCriticality(ctx, proj, withCM)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return e.generateMatrixTables(proj, results, withCM), nil
}

func (e *ExportEngine) buildMatrixTitle(attackerName string, targetName string, showAttacker bool, showTarget bool, withCountermeasures bool) string {
	parts := make([]string, 0, 2)
	if showAttacker {
		parts = append(parts, fmt.Sprintf("%s '%s'", e.lang.T("attacker"), attackerName))
	}
	if showTarget {
		parts = append(parts, fmt.Sprintf("%s '%s'", e.lang.T("target"), targetName))
	}

	prep := e.lang.T("without")
	if withCountermeasures {
		prep = e.lang.T("with")
	}
	suffix := fmt.Sprintf("%s %s", prep, e.lang.T("countermeasures"))

	if len(parts) > 0 {
		return fmt.Sprintf("%s %s %s %s", e.lang.T("criticality_matrix"), e.lang.T("for"), strings.Join(parts, ", "), suffix)
	}
	return fmt.Sprintf("%s %s", e.lang.T("criticality_matrix"), suffix)
}

// BuildMatrixLegendFormat returns the formatted legend string for criticality matrices.
func (e *ExportEngine) BuildMatrixLegendFormat(withCM bool) string {
	if withCM {
		return fmt.Sprintf("%s [+ %s] -> %s [+ %s] (%s, %s)", e.lang.T("intrusion_mode"), e.lang.T("countermeasure"), e.lang.T("effect"), e.lang.T("countermeasure"), e.lang.T("probability"), e.lang.T("severity"))
	}
	return fmt.Sprintf("%s -> %s (%s, %s)", e.lang.T("intrusion_mode"), e.lang.T("effect"), e.lang.T("probability"), e.lang.T("severity"))
}

func capitalizeFirst(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func (e *ExportEngine) buildMatrixTable(title string, inputs []schema.MatrixResult, z int, withCM bool) *schema.MatrixExportTable {
	if len(inputs) == 0 {
		return nil
	}

	legend := make([]schema.MatrixLegendItem, len(inputs))
	cellNumbers := make([][][]string, z)
	for r := 0; r < z; r++ {
		cellNumbers[r] = make([][]string, z)
	}

	zeroNums := make([]string, 0, len(inputs))

	for i, in := range inputs {
		num := in.Number
		if num == "" {
			num = strconv.Itoa(i + 1)
		}
		modePart := in.ModeName
		if in.ModeCountermeasure != "" {
			modePart = fmt.Sprintf("%s + %s", in.ModeName, in.ModeCountermeasure)
		}
		effectPart := in.Effect
		if in.EffectCountermeasure != "" {
			effectPart = fmt.Sprintf("%s + %s", in.Effect, in.EffectCountermeasure)
		}
		if in.ModeCountermeasure == "" && in.EffectCountermeasure == "" && in.Countermeasure != "" {
			effectPart = fmt.Sprintf("%s + %s", in.Effect, in.Countermeasure)
		}
		label := fmt.Sprintf("%s -> %s", modePart, effectPart)
		legend[i] = schema.MatrixLegendItem{
			Number:      num,
			Label:       label,
			Probability: in.Probability,
			Severity:    in.Severity,
		}

		if in.Probability <= 0 || in.Severity <= 0 {
			zeroNums = append(zeroNums, num)
			continue
		}

		rIdx := max(0, min(z-in.GridRow, z-1))
		cIdx := max(0, min(in.GridCol-1, z-1))
		cellNumbers[rIdx][cIdx] = append(cellNumbers[rIdx][cIdx], num)
	}

	totalRows := z + 2
	totalCols := z + 1

	cells := make([][]schema.MatrixExportCell, totalRows)
	for r := 0; r < totalRows; r++ {
		cells[r] = make([]schema.MatrixExportCell, totalCols)
	}

	probHeader := e.lang.T("probability") + " " + e.lang.T("of_occurrence")
	cells[0][0] = schema.MatrixExportCell{
		Text:       probHeader,
		IsHeader:   true,
		BgColorHex: "#e0e0e0",
		RowSpan:    2,
		ColSpan:    1,
	}

	sevHeader := e.lang.T("severity") + " " + e.lang.T("of_consequences")
	cells[0][1] = schema.MatrixExportCell{
		Text:       sevHeader,
		IsHeader:   true,
		BgColorHex: "#e0e0e0",
		RowSpan:    1,
		ColSpan:    z,
	}

	for c := 1; c <= z; c++ {
		cells[1][c] = schema.MatrixExportCell{
			Text:       strconv.Itoa(c),
			IsHeader:   true,
			BgColorHex: "#ececec",
			RowSpan:    1,
			ColSpan:    1,
		}
	}

	for r := 0; r < z; r++ {
		rowIdx := r + 2
		pVal := z - r
		cells[rowIdx][0] = schema.MatrixExportCell{
			Text:       strconv.Itoa(pVal),
			IsHeader:   true,
			BgColorHex: "#ececec",
			RowSpan:    1,
			ColSpan:    1,
		}

		for c := 0; c < z; c++ {
			colIdx := c + 1
			sVal := c + 1
			bgColor := e.eng.EvaluateCellColor(pVal, sVal, z)

			nums := cellNumbers[r][c]
			text := "-"
			if len(nums) > 0 {
				text = strings.Join(nums, ", ")
			}

			cells[rowIdx][colIdx] = schema.MatrixExportCell{
				Text:       text,
				IsHeader:   false,
				BgColorHex: bgColor,
				RowSpan:    1,
				ColSpan:    1,
			}
		}
	}

	mergedRanges := []schema.MatrixMergeRange{
		{StartRow: 0, StartCol: 0, EndRow: 1, EndCol: 0},
		{StartRow: 0, StartCol: 1, EndRow: 0, EndCol: z},
	}

	var zeroNote string
	if len(zeroNums) > 0 {
		zeroNote = fmt.Sprintf("* %s: %s.", strings.Join(zeroNums, ", "), e.lang.T("zero_criticality_note"))
	}

	return &schema.MatrixExportTable{
		WithCM:              withCM,
		Title:               title,
		LegendFormat:        e.BuildMatrixLegendFormat(withCM),
		Legend:              legend,
		ZeroCriticalityNums: zeroNums,
		ZeroCriticalityNote: zeroNote,
		TotalRows:           totalRows,
		TotalCols:           totalCols,
		MergedRanges:        mergedRanges,
		Cells:               cells,
	}
}

func (e *ExportEngine) buildPreparedAssessmentViewSet(ctx context.Context, proj *schema.Project, withCM, isProb bool) (*schema.AssessmentTableViewSet, error) {
	var viewSet *schema.AssessmentTableViewSet
	var err error
	if isProb && !withCM {
		viewSet, err = e.eng.BuildPreProbTable(ctx, proj)
	} else if !isProb && !withCM {
		viewSet, err = e.eng.BuildPreSevTable(ctx, proj)
	} else if isProb && withCM {
		viewSet, err = e.eng.BuildPostProbTable(ctx, proj)
	} else {
		viewSet, err = e.eng.BuildPostSevTable(ctx, proj)
	}
	if err != nil {
		return nil, err
	}
	if viewSet != nil {
		cmHeader := e.lang.T("countermeasure")
		scoreHeader := e.lang.T("score")
		avgHeader := e.lang.T("average")
		forWord := e.lang.T("for")

		prepKey := "without"
		if withCM {
			prepKey = "with"
		}
		suffix := fmt.Sprintf("%s %s", e.lang.T(prepKey), e.lang.T("countermeasures"))

		metricBase := e.lang.T("occurrence_probability")
		if !isProb {
			metricBase = e.lang.T("consequence_severity")
		}

		for i := range viewSet.Tables {
			tbl := &viewSet.Tables[i]
			tbl.ItemHeader = e.lang.T(tbl.ItemHeaderKey)
			tbl.CountermeasureHeader = cmHeader
			tbl.ScoreHeader = scoreHeader
			tbl.AverageHeader = avgHeader

			name := tbl.TargetName
			if isProb {
				name = tbl.AttackerName
			}
			if name != "" {
				tbl.Title = fmt.Sprintf("%s %s %s %s", metricBase, forWord, name, suffix)
			} else {
				tbl.Title = fmt.Sprintf("%s %s", metricBase, suffix)
			}
		}
	}
	return viewSet, nil
}

func (e *ExportEngine) buildConsolidatedDocument(ctx context.Context, proj *schema.Project) (ReportDocument, error) {
	suffixWithout := fmt.Sprintf("%s %s", e.lang.T("without"), e.lang.T("countermeasures"))
	suffixWith := fmt.Sprintf("%s %s", e.lang.T("with"), e.lang.T("countermeasures"))

	sections := make([]ReportSection, 0, 6)

	preProb, errPreProb := e.buildPreparedAssessmentViewSet(ctx, proj, false, true)
	if errPreProb != nil {
		return ReportDocument{}, errPreProb
	}
	if preProb != nil && len(preProb.Tables) > 0 {
		sections = append(sections, ReportSection{
			Title:      fmt.Sprintf("%s %s", e.lang.T("occurrence_probability"), suffixWithout),
			SheetName:  e.lang.T("sheet_opa_pre"),
			Assessment: preProb,
		})
	}

	preSev, errPreSev := e.buildPreparedAssessmentViewSet(ctx, proj, false, false)
	if errPreSev != nil {
		return ReportDocument{}, errPreSev
	}
	if preSev != nil && len(preSev.Tables) > 0 {
		sections = append(sections, ReportSection{
			Title:      fmt.Sprintf("%s %s", e.lang.T("consequence_severity"), suffixWithout),
			SheetName:  e.lang.T("sheet_csa_pre"),
			Assessment: preSev,
		})
	}

	postProb, errPostProb := e.buildPreparedAssessmentViewSet(ctx, proj, true, true)
	if errPostProb != nil {
		return ReportDocument{}, errPostProb
	}
	if postProb != nil && len(postProb.Tables) > 0 {
		sections = append(sections, ReportSection{
			Title:      fmt.Sprintf("%s %s", e.lang.T("occurrence_probability"), suffixWith),
			SheetName:  e.lang.T("sheet_opa_post"),
			Assessment: postProb,
		})
	}

	postSev, errPostSev := e.buildPreparedAssessmentViewSet(ctx, proj, true, false)
	if errPostSev != nil {
		return ReportDocument{}, errPostSev
	}
	if postSev != nil && len(postSev.Tables) > 0 {
		sections = append(sections, ReportSection{
			Title:      fmt.Sprintf("%s %s", e.lang.T("consequence_severity"), suffixWith),
			SheetName:  e.lang.T("sheet_csa_post"),
			Assessment: postSev,
		})
	}

	preMatrices, errPreMat := e.buildMatrixExportTables(ctx, proj, false)
	if errPreMat != nil {
		return ReportDocument{}, errPreMat
	}
	if len(preMatrices) > 0 {
		sections = append(sections, ReportSection{
			Title:     fmt.Sprintf("%s %s", e.lang.T("criticality_matrix"), suffixWithout),
			SheetName: e.lang.T("sheet_mc_pre"),
			Matrices:  preMatrices,
		})
	}

	postMatrices, errPostMat := e.buildMatrixExportTables(ctx, proj, true)
	if errPostMat != nil {
		return ReportDocument{}, errPostMat
	}
	if len(postMatrices) > 0 {
		sections = append(sections, ReportSection{
			Title:     fmt.Sprintf("%s %s", e.lang.T("criticality_matrix"), suffixWith),
			SheetName: e.lang.T("sheet_mc_post"),
			Matrices:  postMatrices,
		})
	}

	title := e.lang.T("consolidated_project_report")

	return ReportDocument{
		ReportCode:     reportCodeConsolidated,
		ProjectHeader:  fmt.Sprintf("%s: %s", e.lang.T("project"), proj.Name),
		AppName:        e.lang.T("app_name"),
		Title:          title,
		IsConsolidated: true,
		Experts:        proj.Experts,
		ExpertsLabel:   e.lang.T("experts"),
		WeightLabel:    e.lang.T("weight"),
		Sections:       sections,
	}, nil
}

func prepareNamedOutputDir(proj *schema.Project, doc ReportDocument, ext string) (string, error) {
	shortCode := doc.ReportCode
	if shortCode == "" {
		shortCode = reportCodeConsolidated
	}
	sanitizedProjName := sanitizeFileName(proj.Name)
	if sanitizedProjName == "" {
		sanitizedProjName = defaultProjectName
	}
	outDir := filepath.Join(resultsDir, sanitizedProjName)
	if err := os.MkdirAll(outDir, 0750); err != nil {
		return "", err
	}
	timestamp := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("%s_%s_%s.%s", shortCode, sanitizedProjName, timestamp, ext)
	return filepath.Join(outDir, filename), nil
}

func sanitizeFileName(name string) string {
	r := strings.NewReplacer(" ", "_", "/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", ".", "_")
	return r.Replace(name)
}
