// Package controller acts as the UI Connector bridging user interface requests to Core business logic.
package controller

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"imeca/pkg/engine"
	"imeca/pkg/export"
	"imeca/pkg/schema"
	"imeca/pkg/service"
)

// ExpertView represents expert details for UI presentation.
type ExpertView struct {
	ID     string
	Name   string
	Weight float64
}

// AttackerView represents threat attacker context for UI presentation.
type AttackerView struct {
	ID   string
	Name string
}

// TargetView represents target context for UI presentation.
type TargetView struct {
	ID   string
	Name string
}

// IntrusionModeView represents an intrusion mode for UI presentation.
type IntrusionModeView struct {
	ID            string
	Name          string
	Probabilities map[string]map[string]float64
}

// EffectView represents an impact effect for UI presentation.
type EffectView struct {
	ID         string
	Name       string
	Severities map[string]map[string]float64
}

// IntrusionEffectMappingView represents a linkage between intrusion mode and effect.
type IntrusionEffectMappingView struct {
	ID                string
	IntrusionModeID   string
	IntrusionModeName string
	EffectID          string
	EffectName        string
}

// CountermeasureView represents a safeguard for UI presentation.
type CountermeasureView struct {
	ID   string
	Name string
}

// CountermeasureIntrusionMappingView links a countermeasure to an intrusion mode.
type CountermeasureIntrusionMappingView struct {
	ID                 string
	CountermeasureID   string
	CountermeasureName string
	IntrusionModeID    string
	IntrusionModeName  string
	PostProbabilities  map[string]map[string]float64
}

// CountermeasureEffectMappingView links a countermeasure to an effect.
type CountermeasureEffectMappingView struct {
	ID                 string
	CountermeasureID   string
	CountermeasureName string
	EffectID           string
	EffectName         string
	PostSeverities     map[string]map[string]float64
}

// ProjectView encapsulates project metadata and entity slices for the CLI layer.
type ProjectView struct {
	ID                              string
	Name                            string
	MaxScale                        float64
	MatrixSize                      int
	Experts                         []ExpertView
	Attackers                       []AttackerView
	Targets                         []TargetView
	IntrusionModes                  []IntrusionModeView
	Effects                         []EffectView
	IntrusionEffectMappings         []IntrusionEffectMappingView
	Countermeasures                 []CountermeasureView
	CountermeasureIntrusionMappings []CountermeasureIntrusionMappingView
	CountermeasureEffectMappings    []CountermeasureEffectMappingView
	CreatedAt                       time.Time
	UpdatedAt                       time.Time
}

// MatrixCellView represents a cell in the criticality matrix.
type MatrixCellView struct {
	Row        int
	Col        int
	HexBgColor string
	PreItems   []string
	PostItems  []string
}

// MatrixGridView represents the full z x z criticality matrix grid for presentation.
type MatrixGridView struct {
	Size  int
	Cells [][]MatrixCellView
}

// Controller orchestrates workflow operations between CLI and Core/Engine/Export layers.
type Controller struct {
	service  *service.Service
	engine   engine.Engine
	exporter *export.ExportEngine
}

// NewController initializes core dependencies and constructs a new Controller instance.
func NewController(dbPath ...string) (*Controller, error) {
	svc, errSvc := service.NewService(dbPath...)
	if errSvc != nil {
		return nil, errSvc
	}
	imecaEng := engine.NewIMECAEngine()
	exportEng, errExp := export.New(imecaEng, svc)
	if errExp != nil {
		return nil, errors.Join(errExp, svc.Close())
	}
	return &Controller{
		service:  svc,
		engine:   imecaEng,
		exporter: exportEng,
	}, nil
}

// Close releases resources held by underlying controller services.
func (c *Controller) Close() error {
	if c == nil || c.service == nil {
		return nil
	}
	return c.service.Close()
}

// CreateProject creates a new project and returns its UI view model.
func (c *Controller) CreateProject(ctx context.Context, name string) (*ProjectView, error) {
	proj, err := c.service.CreateProject(ctx, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// GetProject retrieves a project by ID and returns its UI view model.
func (c *Controller) GetProject(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ListProjects returns all saved projects as UI view models.
func (c *Controller) ListProjects(ctx context.Context) ([]*ProjectView, error) {
	projects, err := c.service.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]*ProjectView, 0, len(projects))
	for _, p := range projects {
		views = append(views, mapProjectToView(p))
	}
	slices.SortFunc(views, func(a, b *ProjectView) int {
		return compareFold(a.Name, b.Name)
	})
	return views, nil
}

func compareFold(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		rA, sizeA := utf8.DecodeRuneInString(a)
		rB, sizeB := utf8.DecodeRuneInString(b)
		a = a[sizeA:]
		b = b[sizeB:]

		lowA := unicode.ToLower(rA)
		lowB := unicode.ToLower(rB)
		if lowA != lowB {
			return cmp.Compare(lowA, lowB)
		}
	}
	return cmp.Compare(len(a), len(b))
}

// DeleteProject removes a project.
func (c *Controller) DeleteProject(ctx context.Context, id string) error {
	return c.service.DeleteProject(ctx, id)
}

// UpdateProjectName renames a project and returns its updated view model.
func (c *Controller) UpdateProjectName(ctx context.Context, id string, name string) (*ProjectView, error) {
	proj, err := c.service.UpdateProjectName(ctx, id, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// SetMaxScale sets maximum scoring scale.
func (c *Controller) SetMaxScale(ctx context.Context, id string, scale float64) (*ProjectView, error) {
	proj, err := c.service.SetMaxScale(ctx, id, scale)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// SetMatrixSize sets criticality matrix grid dimension.
func (c *Controller) SetMatrixSize(ctx context.Context, id string, size int) (*ProjectView, error) {
	proj, err := c.service.SetMatrixSize(ctx, id, size)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddExpert adds an expert to project.
func (c *Controller) AddExpert(ctx context.Context, id string, name string, weight float64) (*ProjectView, error) {
	proj, err := c.service.AddExpert(ctx, id, name, weight)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// EditExpert updates expert details.
func (c *Controller) EditExpert(ctx context.Context, id string, expertID string, name string, weight float64) (*ProjectView, error) {
	proj, err := c.service.EditExpert(ctx, id, expertID, name, weight)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveExpert deletes an expert.
func (c *Controller) RemoveExpert(ctx context.Context, id string, expertID string) (*ProjectView, error) {
	proj, err := c.service.RemoveExpert(ctx, id, expertID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearExperts resets expert list to default Expert 1.
func (c *Controller) ClearExperts(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearExperts(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddAttacker adds an attacker.
func (c *Controller) AddAttacker(ctx context.Context, id string, name string) (*ProjectView, error) {
	proj, err := c.service.AddAttacker(ctx, id, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// EditAttacker updates attacker name.
func (c *Controller) EditAttacker(ctx context.Context, id string, attackerID string, name string) (*ProjectView, error) {
	proj, err := c.service.EditAttacker(ctx, id, attackerID, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveAttacker deletes an attacker.
func (c *Controller) RemoveAttacker(ctx context.Context, id string, attackerID string) (*ProjectView, error) {
	proj, err := c.service.RemoveAttacker(ctx, id, attackerID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearAttackers resets attacker list to default Attacker 1.
func (c *Controller) ClearAttackers(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearAttackers(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddTarget adds a target.
func (c *Controller) AddTarget(ctx context.Context, id string, name string) (*ProjectView, error) {
	proj, err := c.service.AddTarget(ctx, id, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// EditTarget updates target name.
func (c *Controller) EditTarget(ctx context.Context, id string, targetID string, name string) (*ProjectView, error) {
	proj, err := c.service.EditTarget(ctx, id, targetID, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveTarget deletes a target.
func (c *Controller) RemoveTarget(ctx context.Context, id string, targetID string) (*ProjectView, error) {
	proj, err := c.service.RemoveTarget(ctx, id, targetID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearTargets resets target list to default Target 1.
func (c *Controller) ClearTargets(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearTargets(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddIntrusionMode adds an intrusion mode.
func (c *Controller) AddIntrusionMode(ctx context.Context, projID string, view IntrusionModeView) (*ProjectView, error) {
	mode := mapIntrusionModeViewToDomain(view)
	proj, err := c.service.AddIntrusionMode(ctx, projID, mode)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// UpdateIntrusionMode updates an existing intrusion mode.
func (c *Controller) UpdateIntrusionMode(ctx context.Context, projID string, view IntrusionModeView) (*ProjectView, error) {
	mode := mapIntrusionModeViewToDomain(view)
	proj, err := c.service.UpdateIntrusionMode(ctx, projID, mode)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

func mapIntrusionModeViewToDomain(v IntrusionModeView) schema.IntrusionMode {
	return schema.IntrusionMode{
		ID:            v.ID,
		Name:          v.Name,
		Probabilities: v.Probabilities,
	}
}

// RemoveIntrusionMode deletes an intrusion mode and associated mappings.
func (c *Controller) RemoveIntrusionMode(ctx context.Context, projID string, modeID string) (*ProjectView, error) {
	proj, err := c.service.RemoveIntrusionMode(ctx, projID, modeID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearIntrusionModes clears all intrusion modes.
func (c *Controller) ClearIntrusionModes(ctx context.Context, projID string) (*ProjectView, error) {
	proj, err := c.service.ClearIntrusionModes(ctx, projID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddEffect adds an effect.
func (c *Controller) AddEffect(ctx context.Context, projID string, view EffectView) (*ProjectView, error) {
	effect := schema.Effect{
		ID:         view.ID,
		Name:       view.Name,
		Severities: view.Severities,
	}
	proj, err := c.service.AddEffect(ctx, projID, effect)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// UpdateEffect updates an existing effect.
func (c *Controller) UpdateEffect(ctx context.Context, projID string, view EffectView) (*ProjectView, error) {
	effect := schema.Effect{
		ID:         view.ID,
		Name:       view.Name,
		Severities: view.Severities,
	}
	proj, err := c.service.UpdateEffect(ctx, projID, effect)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveEffect deletes an effect and associated mappings.
func (c *Controller) RemoveEffect(ctx context.Context, projID string, effectID string) (*ProjectView, error) {
	proj, err := c.service.RemoveEffect(ctx, projID, effectID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearEffects clears all effects.
func (c *Controller) ClearEffects(ctx context.Context, projID string) (*ProjectView, error) {
	proj, err := c.service.ClearEffects(ctx, projID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddMapping links an intrusion mode to an effect.
func (c *Controller) AddMapping(ctx context.Context, projID string, modeID string, effectID string) (*ProjectView, error) {
	proj, err := c.service.AddMapping(ctx, projID, modeID, effectID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveMapping deletes an intrusion-effect link.
func (c *Controller) RemoveMapping(ctx context.Context, projID string, mappingID string) (*ProjectView, error) {
	proj, err := c.service.RemoveMapping(ctx, projID, mappingID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearMappings removes all intrusion-effect links.
func (c *Controller) ClearMappings(ctx context.Context, projID string) (*ProjectView, error) {
	proj, err := c.service.ClearMappings(ctx, projID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddCountermeasure adds a countermeasure safeguard.
func (c *Controller) AddCountermeasure(ctx context.Context, id string, name string) (*ProjectView, error) {
	proj, err := c.service.AddCountermeasure(ctx, id, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// EditCountermeasure updates countermeasure name.
func (c *Controller) EditCountermeasure(ctx context.Context, id string, cmID string, name string) (*ProjectView, error) {
	proj, err := c.service.EditCountermeasure(ctx, id, cmID, name)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveCountermeasure deletes a countermeasure.
func (c *Controller) RemoveCountermeasure(ctx context.Context, id string, cmID string) (*ProjectView, error) {
	proj, err := c.service.RemoveCountermeasure(ctx, id, cmID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearCountermeasures resets all countermeasures and their mappings.
func (c *Controller) ClearCountermeasures(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearCountermeasures(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddCountermeasureIntrusionMapping links a countermeasure to an intrusion mode.
func (c *Controller) AddCountermeasureIntrusionMapping(ctx context.Context, id string, cmID string, modeID string, postProbs map[string]map[string]float64) (*ProjectView, error) {
	proj, err := c.service.AddCountermeasureIntrusionMapping(ctx, id, cmID, modeID, postProbs)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveCountermeasureIntrusionMapping deletes an intrusion mode mapping.
func (c *Controller) RemoveCountermeasureIntrusionMapping(ctx context.Context, id string, mapID string) (*ProjectView, error) {
	proj, err := c.service.RemoveCountermeasureIntrusionMapping(ctx, id, mapID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearCountermeasureIntrusionMappings clears all intrusion mode mappings.
func (c *Controller) ClearCountermeasureIntrusionMappings(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearCountermeasureIntrusionMappings(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// AddCountermeasureEffectMapping links a countermeasure to an effect.
func (c *Controller) AddCountermeasureEffectMapping(ctx context.Context, id string, cmID string, effectID string, postSeverities map[string]map[string]float64) (*ProjectView, error) {
	proj, err := c.service.AddCountermeasureEffectMapping(ctx, id, cmID, effectID, postSeverities)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// RemoveCountermeasureEffectMapping deletes an effect mapping.
func (c *Controller) RemoveCountermeasureEffectMapping(ctx context.Context, id string, mapID string) (*ProjectView, error) {
	proj, err := c.service.RemoveCountermeasureEffectMapping(ctx, id, mapID)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// ClearCountermeasureEffectMappings clears all effect mappings.
func (c *Controller) ClearCountermeasureEffectMappings(ctx context.Context, id string) (*ProjectView, error) {
	proj, err := c.service.ClearCountermeasureEffectMappings(ctx, id)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// UpdateCountermeasureIntrusionMapping updates post-probabilities of an intrusion mode mapping.
func (c *Controller) UpdateCountermeasureIntrusionMapping(ctx context.Context, id string, mapID string, postProbs map[string]map[string]float64) (*ProjectView, error) {
	proj, err := c.service.UpdateCountermeasureIntrusionMapping(ctx, id, mapID, postProbs)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// UpdateCountermeasureEffectMapping updates post-severities of an effect mapping.
func (c *Controller) UpdateCountermeasureEffectMapping(ctx context.Context, id string, mapID string, postSeverities map[string]map[string]float64) (*ProjectView, error) {
	proj, err := c.service.UpdateCountermeasureEffectMapping(ctx, id, mapID, postSeverities)
	if err != nil {
		return nil, err
	}
	return mapProjectToView(proj), nil
}

// GetMatrixGrid builds the z x z grid as a UI view model.
func (c *Controller) GetMatrixGrid(ctx context.Context, projID string) (*MatrixGridView, error) {
	proj, err := c.service.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	grid, errGrid := c.engine.BuildMatrixGrid(ctx, proj)
	if errGrid != nil {
		return nil, errGrid
	}
	if grid == nil {
		return nil, nil
	}
	cells := make([][]MatrixCellView, len(grid.Cells))
	for r := 0; r < len(grid.Cells); r++ {
		cells[r] = make([]MatrixCellView, len(grid.Cells[r]))
		for col := 0; col < len(grid.Cells[r]); col++ {
			cells[r][col] = MatrixCellView{
				Row:        grid.Cells[r][col].Row,
				Col:        grid.Cells[r][col].Col,
				HexBgColor: grid.Cells[r][col].HexBgColor,
				PreItems:   grid.Cells[r][col].PreItems,
				PostItems:  grid.Cells[r][col].PostItems,
			}
		}
	}
	return &MatrixGridView{
		Size:  grid.Size,
		Cells: cells,
	}, nil
}

// ExportOptionView represents an export option for UI presentation.
type ExportOptionView = schema.ExportOption

// GetExportOptions queries dynamic export options from ExportEngine.
func (c *Controller) GetExportOptions() []ExportOptionView {
	return c.exporter.GetExportOptions()
}

// Export delegates document generation to ExportEngine with specified target and options.
func (c *Controller) Export(ctx context.Context, projID, key, target string, withCM bool) (string, error) {
	return c.exporter.Export(ctx, projID, key, target, withCM)
}

// GetMatrixLegendFormat delegates matrix legend format string generation to ExportEngine.
func (c *Controller) GetMatrixLegendFormat(withCM bool) string {
	return c.exporter.BuildMatrixLegendFormat(withCM)
}

// GetMatrixTables retrieves fully prepared criticality matrix tables from ExportEngine.
func (c *Controller) GetMatrixTables(ctx context.Context, projID string, withCM bool) ([]MatrixExportTableView, error) {
	return c.exporter.BuildMatrixExportTables(ctx, projID, withCM)
}

func mapProjectToView(p *schema.Project) *ProjectView {
	if p == nil {
		return nil
	}
	experts := make([]ExpertView, 0, len(p.Experts))
	for _, e := range p.Experts {
		experts = append(experts, ExpertView{
			ID:     e.ID,
			Name:   e.Name,
			Weight: e.Weight,
		})
	}

	attackers := make([]AttackerView, 0, len(p.Attackers))
	for _, a := range p.Attackers {
		attackers = append(attackers, AttackerView{
			ID:   a.ID,
			Name: a.Name,
		})
	}

	targets := make([]TargetView, 0, len(p.Targets))
	for _, t := range p.Targets {
		targets = append(targets, TargetView{
			ID:   t.ID,
			Name: t.Name,
		})
	}

	modes := make([]IntrusionModeView, 0, len(p.IntrusionModes))
	modeNameMap := make(map[string]string, len(p.IntrusionModes))
	for _, m := range p.IntrusionModes {
		modeNameMap[m.ID] = m.Name
		modes = append(modes, IntrusionModeView{
			ID:            m.ID,
			Name:          m.Name,
			Probabilities: m.Probabilities,
		})
	}

	effects := make([]EffectView, 0, len(p.Effects))
	effectNameMap := make(map[string]string, len(p.Effects))
	for _, ef := range p.Effects {
		effectNameMap[ef.ID] = ef.Name
		effects = append(effects, EffectView{
			ID:         ef.ID,
			Name:       ef.Name,
			Severities: ef.Severities,
		})
	}

	mappings := make([]IntrusionEffectMappingView, 0, len(p.IntrusionEffectMappings))
	for _, mp := range p.IntrusionEffectMappings {
		mappings = append(mappings, IntrusionEffectMappingView{
			ID:                mp.ID,
			IntrusionModeID:   mp.IntrusionModeID,
			IntrusionModeName: modeNameMap[mp.IntrusionModeID],
			EffectID:          mp.EffectID,
			EffectName:        effectNameMap[mp.EffectID],
		})
	}

	cms := make([]CountermeasureView, 0, len(p.Countermeasures))
	cmNameMap := make(map[string]string, len(p.Countermeasures))
	for _, cm := range p.Countermeasures {
		cmNameMap[cm.ID] = cm.Name
		cms = append(cms, CountermeasureView{
			ID:   cm.ID,
			Name: cm.Name,
		})
	}

	cmIntrusionMaps := make([]CountermeasureIntrusionMappingView, 0, len(p.CountermeasureIntrusionMappings))
	for _, mp := range p.CountermeasureIntrusionMappings {
		cmIntrusionMaps = append(cmIntrusionMaps, CountermeasureIntrusionMappingView{
			ID:                 mp.ID,
			CountermeasureID:   mp.CountermeasureID,
			CountermeasureName: cmNameMap[mp.CountermeasureID],
			IntrusionModeID:    mp.IntrusionModeID,
			IntrusionModeName:  modeNameMap[mp.IntrusionModeID],
			PostProbabilities:  mp.PostProbabilities,
		})
	}

	cmEffectMaps := make([]CountermeasureEffectMappingView, 0, len(p.CountermeasureEffectMappings))
	for _, mp := range p.CountermeasureEffectMappings {
		cmEffectMaps = append(cmEffectMaps, CountermeasureEffectMappingView{
			ID:                 mp.ID,
			CountermeasureID:   mp.CountermeasureID,
			CountermeasureName: cmNameMap[mp.CountermeasureID],
			EffectID:           mp.EffectID,
			EffectName:         effectNameMap[mp.EffectID],
			PostSeverities:     mp.PostSeverities,
		})
	}

	return &ProjectView{
		ID:                              p.ID,
		Name:                            p.Name,
		MaxScale:                        p.MaxScale,
		MatrixSize:                      p.MatrixSize,
		Experts:                         experts,
		Attackers:                       attackers,
		Targets:                         targets,
		IntrusionModes:                  modes,
		Effects:                         effects,
		IntrusionEffectMappings:         mappings,
		Countermeasures:                 cms,
		CountermeasureIntrusionMappings: cmIntrusionMaps,
		CountermeasureEffectMappings:    cmEffectMaps,
		CreatedAt:                       p.CreatedAt,
		UpdatedAt:                       p.UpdatedAt,
	}
}

// ScoreCellView represents a single cell score within an assessment table.
type ScoreCellView = schema.ScoreCell

// AssessmentTableRowView represents a single row within an assessment table.
type AssessmentTableRowView = schema.AssessmentTableRow

// AssessmentTableView represents an assessment table for UI presentation.
type AssessmentTableView = schema.AssessmentTable

// AssessmentTableViewSet contains a collection of assessment tables for a project.
type AssessmentTableViewSet = schema.AssessmentTableViewSet

// MatrixExportTableView represents a criticality matrix export table.
type MatrixExportTableView = schema.MatrixExportTable

// MatrixLegendItemView represents a legend entry for matrix visualizations.
type MatrixLegendItemView = schema.MatrixLegendItem

// ReportDocumentView represents a prepared document specification.
type ReportDocumentView = export.ReportDocument

// BuildDocument constructs a complete ReportDocument for the given project target via ExportEngine.
func (c *Controller) BuildDocument(ctx context.Context, projID, target string, withCM bool) (ReportDocumentView, error) {
	return c.exporter.BuildDocument(ctx, projID, target, withCM)
}

// GetAssessmentTables retrieves prepared assessment tables for a given target and countermeasure state.
func (c *Controller) GetAssessmentTables(ctx context.Context, projID, target string, withCM bool) (*AssessmentTableViewSet, error) {
	doc, err := c.exporter.BuildDocument(ctx, projID, target, withCM)
	if err != nil {
		return nil, err
	}
	if len(doc.Sections) == 0 {
		return nil, nil
	}
	return doc.Sections[0].Assessment, nil
}
