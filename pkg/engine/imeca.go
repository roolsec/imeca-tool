package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"imeca/pkg/schema"
)

// ErrNilProjectMsg defines the standard error message for nil project references.
const ErrNilProjectMsg = "project cannot be nil"

// ErrNilProject indicates that a nil project pointer was provided to the engine.
var ErrNilProject = errors.New(ErrNilProjectMsg)

// IMECAEngine implements the analytical engine for the IMECA methodology.
type IMECAEngine struct{}

// NewIMECAEngine returns a new instance of IMECAEngine.
func NewIMECAEngine() *IMECAEngine {
	return &IMECAEngine{}
}

// MatrixCriticalityTiersCount specifies the number of dynamic criticality gradations (e.g., 3, 4, 5).
// Changing this value automatically re-interpolates the palette across all reports and CLI.
const MatrixCriticalityTiersCount = 9

type rgbColor struct {
	r, g, b uint8
}

func interpolateGradientRGB(t float64) string {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}

	colorGreen := rgbColor{67, 160, 71}
	colorYellow := rgbColor{253, 216, 53}
	colorRed := rgbColor{229, 57, 53}

	var c1, c2 rgbColor
	var factor float64

	if t <= 0.5 {
		c1, c2 = colorGreen, colorYellow
		factor = t / 0.5
	} else {
		c1, c2 = colorYellow, colorRed
		factor = (t - 0.5) / 0.5
	}

	r := uint8(float64(c1.r) + factor*float64(int(c2.r)-int(c1.r)))
	g := uint8(float64(c1.g) + factor*float64(int(c2.g)-int(c1.g)))
	b := uint8(float64(c1.b) + factor*float64(int(c2.b)-int(c1.b)))

	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// EvaluateCellColor returns the background HEX color for grid coordinates (P, S) in a z x z matrix.
func (e *IMECAEngine) EvaluateCellColor(p int, s int, z int) string {
	if z <= 1 {
		return interpolateGradientRGB(0)
	}

	tiers := MatrixCriticalityTiersCount
	if tiers <= 0 {
		tiers = 3
	}

	ratio := float64(p+s-2) / float64(2*(z-1))
	tierIdx := int(ratio * float64(tiers))
	tierIdx = max(0, min(tierIdx, tiers-1))

	var t float64
	if tiers > 1 {
		t = float64(tierIdx) / float64(tiers-1)
	}
	return interpolateGradientRGB(t)
}

// DiscretizeScore maps a continuous numerical score [0, maxScale] to a discrete grid coordinate [1, matrixSize].
func (e *IMECAEngine) DiscretizeScore(score float64, maxScale float64, matrixSize int) int {
	if matrixSize <= 0 {
		matrixSize = 3
	}
	if maxScale <= 0 {
		maxScale = 100.0
	}
	if score <= 0 {
		return 1
	}
	if score >= maxScale {
		return matrixSize
	}
	step := maxScale / float64(matrixSize)
	coord := int(math.Floor(score/step)) + 1
	if coord > matrixSize {
		return matrixSize
	}
	return coord
}

func buildModeEffects(proj *schema.Project) []schema.ModeEffect {
	if proj == nil || len(proj.IntrusionEffectMappings) == 0 {
		return []schema.ModeEffect{}
	}

	modeMap := make(map[string]schema.IntrusionMode, len(proj.IntrusionModes))
	for _, m := range proj.IntrusionModes {
		modeMap[m.ID] = m
	}
	effectMap := make(map[string]schema.Effect, len(proj.Effects))
	for _, ef := range proj.Effects {
		effectMap[ef.ID] = ef
	}

	synthesized := make([]schema.ModeEffect, 0, len(proj.IntrusionEffectMappings))
	for _, mp := range proj.IntrusionEffectMappings {
		m, hasM := modeMap[mp.IntrusionModeID]
		ef, hasE := effectMap[mp.EffectID]
		if !hasM || !hasE {
			continue
		}
		synthesized = append(synthesized, schema.ModeEffect{
			ID:                  fmt.Sprintf("synth_%s_%s", m.ID, ef.ID),
			ModeName:            m.Name,
			EffectName:          ef.Name,
			IntrusionModeID:     m.ID,
			EffectID:            ef.ID,
			GlobalProbabilities: m.Probabilities,
			Severities:          ef.Severities,
		})
	}
	return synthesized
}

// CalculateCriticality computes aggregated criticality scores for all mode-effect combinations.
func (e *IMECAEngine) CalculateCriticality(ctx context.Context, proj *schema.Project, withCM bool) ([]schema.MatrixResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, ErrNilProject
	}

	expertWeights := getExpertWeightMap(proj.Experts)
	modeEffects := buildModeEffects(proj)
	results := make([]schema.MatrixResult, 0, len(modeEffects)*len(proj.Attackers)*len(proj.Targets))

	var intrusionMap map[string][]schema.CountermeasureIntrusionMapping
	var effectMap map[string][]schema.CountermeasureEffectMapping
	var cmNameMap map[string]string
	var modeIDByName map[string]string
	var effectIDByName map[string]string

	if withCM {
		intrusionMap = make(map[string][]schema.CountermeasureIntrusionMapping, len(proj.CountermeasureIntrusionMappings))
		for _, mp := range proj.CountermeasureIntrusionMappings {
			intrusionMap[mp.IntrusionModeID] = append(intrusionMap[mp.IntrusionModeID], mp)
		}
		effectMap = make(map[string][]schema.CountermeasureEffectMapping, len(proj.CountermeasureEffectMappings))
		for _, mp := range proj.CountermeasureEffectMappings {
			effectMap[mp.EffectID] = append(effectMap[mp.EffectID], mp)
		}
		cmNameMap = make(map[string]string, len(proj.Countermeasures))
		for _, cm := range proj.Countermeasures {
			cmNameMap[cm.ID] = cm.Name
		}
		modeIDByName = make(map[string]string, len(proj.IntrusionModes))
		for _, m := range proj.IntrusionModes {
			modeIDByName[m.Name] = m.ID
		}
		effectIDByName = make(map[string]string, len(proj.Effects))
		for _, ef := range proj.Effects {
			effectIDByName[ef.Name] = ef.ID
		}
	}

	for meIdx, me := range modeEffects {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		var cmIDs []string
		var modeMappings []schema.CountermeasureIntrusionMapping
		var effectMappings []schema.CountermeasureEffectMapping
		if withCM {
			modeID := me.IntrusionModeID
			if modeID == "" {
				modeID = modeIDByName[me.ModeName]
			}

			effectID := me.EffectID
			if effectID == "" {
				effectID = effectIDByName[me.EffectName]
			}

			modeMappings = intrusionMap[modeID]
			effectMappings = effectMap[effectID]

			cmIDs = make([]string, 0, len(modeMappings)+len(effectMappings))
			for _, mp := range modeMappings {
				if !slices.Contains(cmIDs, mp.CountermeasureID) {
					cmIDs = append(cmIDs, mp.CountermeasureID)
				}
			}
			for _, mp := range effectMappings {
				if !slices.Contains(cmIDs, mp.CountermeasureID) {
					cmIDs = append(cmIDs, mp.CountermeasureID)
				}
			}

			if len(cmIDs) == 0 {
				continue
			}
		}

		for _, atk := range proj.Attackers {
			for _, tgt := range proj.Targets {
				baseSev := calcWeightedAverage(me.Severities[tgt.ID], expertWeights)
				baseProb := calcWeightedAverage(me.GlobalProbabilities[atk.ID], expertWeights)

				if !withCM {
					criticalityScore := baseSev * baseProb
					gridRow := e.DiscretizeScore(baseProb, proj.MaxScale, proj.MatrixSize)
					gridCol := e.DiscretizeScore(baseSev, proj.MaxScale, proj.MatrixSize)

					results = append(results, schema.MatrixResult{
						Number:           strconv.Itoa(meIdx + 1),
						ModeEffectID:     me.ID,
						ModeName:         me.ModeName,
						Effect:           me.EffectName,
						AttackerID:       atk.ID,
						AttackerName:     atk.Name,
						TargetID:         tgt.ID,
						TargetName:       tgt.Name,
						Probability:      baseProb,
						Severity:         baseSev,
						CriticalityScore: criticalityScore,
						GridRow:          gridRow,
						GridCol:          gridCol,
					})
					continue
				}

				validCMIdx := 0
				for _, cmID := range cmIDs {
					cmName := cmNameMap[cmID]
					if cmName == "" {
						continue
					}
					itemNum := formatMatrixItemNumber(meIdx+1, validCMIdx)
					validCMIdx++

					var modeCM, effectCM string
					avgProb := baseProb
					for _, mp := range modeMappings {
						if mp.CountermeasureID == cmID {
							modeCM = cmName
							if scores, ok := mp.PostProbabilities[atk.ID]; ok {
								avgProb = calcWeightedAverage(scores, expertWeights)
							}
							break
						}
					}

					avgSev := baseSev
					for _, mp := range effectMappings {
						if mp.CountermeasureID == cmID {
							effectCM = cmName
							if scores, ok := mp.PostSeverities[tgt.ID]; ok {
								avgSev = calcWeightedAverage(scores, expertWeights)
							}
							break
						}
					}

					criticalityScore := avgSev * avgProb
					gridRow := e.DiscretizeScore(avgProb, proj.MaxScale, proj.MatrixSize)
					gridCol := e.DiscretizeScore(avgSev, proj.MaxScale, proj.MatrixSize)

					results = append(results, schema.MatrixResult{
						Number:               itemNum,
						ModeEffectID:         me.ID,
						ModeName:             me.ModeName,
						Effect:               me.EffectName,
						Countermeasure:       cmName,
						ModeCountermeasure:   modeCM,
						EffectCountermeasure: effectCM,
						AttackerID:           atk.ID,
						AttackerName:         atk.Name,
						TargetID:             tgt.ID,
						TargetName:           tgt.Name,
						Probability:          avgProb,
						Severity:             avgSev,
						CriticalityScore:     criticalityScore,
						GridRow:              gridRow,
						GridCol:              gridCol,
					})
				}
			}
		}
	}
	return results, nil
}

// formatMatrixItemNumber formats a post-countermeasure matrix item label as "<parent><letter>" (e.g., 1a, 1b).
func formatMatrixItemNumber(parentNum int, cmIdx int) string {
	var buf [8]byte
	pos := len(buf)
	n := cmIdx
	for {
		pos--
		buf[pos] = byte('a' + n%26)
		n = n/26 - 1
		if n < 0 {
			break
		}
	}
	return strconv.Itoa(parentNum) + string(buf[pos:])
}

// BuildMatrixGrid constructs the z x z grid structure for criticality matrix visualization.
func (e *IMECAEngine) BuildMatrixGrid(ctx context.Context, proj *schema.Project) (*schema.MatrixGrid, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, ErrNilProject
	}

	z := proj.MatrixSize
	if z <= 0 {
		z = 3
	}

	grid := &schema.MatrixGrid{
		Size:  z,
		Cells: make([][]schema.MatrixCell, z),
	}

	for r := 0; r < z; r++ {
		grid.Cells[r] = make([]schema.MatrixCell, z)
		for c := 0; c < z; c++ {
			pVal := z - r
			sVal := c + 1
			grid.Cells[r][c] = schema.MatrixCell{
				Row:        pVal,
				Col:        sVal,
				HexBgColor: e.EvaluateCellColor(pVal, sVal, z),
				PreItems:   make([]string, 0),
				PostItems:  make([]string, 0),
			}
		}
	}

	preResults, errPre := e.CalculateCriticality(ctx, proj, false)
	if errPre != nil {
		return nil, errPre
	}
	for _, pr := range preResults {
		rIdx := z - pr.GridRow
		cIdx := pr.GridCol - 1
		if rIdx >= 0 && rIdx < z && cIdx >= 0 && cIdx < z {
			label := fmt.Sprintf("%s (%s)", pr.ModeName, pr.TargetName)
			grid.Cells[rIdx][cIdx].PreItems = append(grid.Cells[rIdx][cIdx].PreItems, label)
		}
	}

	postResults, errPost := e.CalculateCriticality(ctx, proj, true)
	if errPost != nil {
		return nil, errPost
	}
	for _, postR := range postResults {
		rIdx := z - postR.GridRow
		cIdx := postR.GridCol - 1
		if rIdx >= 0 && rIdx < z && cIdx >= 0 && cIdx < z {
			var label string
			if postR.ModeCountermeasure != "" && postR.EffectCountermeasure != "" {
				label = fmt.Sprintf("%s + %s -> %s + %s", postR.ModeName, postR.ModeCountermeasure, postR.Effect, postR.EffectCountermeasure)
			} else if postR.ModeCountermeasure != "" {
				label = fmt.Sprintf("%s + %s -> %s", postR.ModeName, postR.ModeCountermeasure, postR.Effect)
			} else if postR.EffectCountermeasure != "" {
				label = fmt.Sprintf("%s -> %s + %s", postR.ModeName, postR.Effect, postR.EffectCountermeasure)
			} else {
				label = fmt.Sprintf("%s [Post: %s]", postR.ModeName, postR.Countermeasure)
			}
			grid.Cells[rIdx][cIdx].PostItems = append(grid.Cells[rIdx][cIdx].PostItems, label)
		}
	}

	return grid, nil
}

func calcWeightedAverage(scores map[string]float64, weights map[string]float64) float64 {
	avg, ok := computeWeightedAverage(scores, weights)
	if !ok {
		return 0
	}
	return avg
}

func getExpertWeightMap(experts []schema.Expert) map[string]float64 {
	m := make(map[string]float64, len(experts))
	for _, exp := range experts {
		m[exp.ID] = exp.Weight
	}
	return m
}

// BuildPreProbTable constructs occurrence probability assessment tables prior to countermeasure implementation.
func (e *IMECAEngine) BuildPreProbTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error) {
	return e.buildAssessmentTable(ctx, proj, false, true)
}

// BuildPreSevTable constructs consequence severity assessment tables prior to countermeasure implementation.
func (e *IMECAEngine) BuildPreSevTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error) {
	return e.buildAssessmentTable(ctx, proj, false, false)
}

// BuildPostProbTable constructs occurrence probability assessment tables following countermeasure implementation.
func (e *IMECAEngine) BuildPostProbTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error) {
	return e.buildAssessmentTable(ctx, proj, true, true)
}

// BuildPostSevTable constructs consequence severity assessment tables following countermeasure implementation.
func (e *IMECAEngine) BuildPostSevTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error) {
	return e.buildAssessmentTable(ctx, proj, true, false)
}

func (e *IMECAEngine) buildAssessmentTable(ctx context.Context, proj *schema.Project, withCM, isProb bool) (*schema.AssessmentTableViewSet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, ErrNilProject
	}

	if withCM && len(proj.Countermeasures) == 0 {
		return &schema.AssessmentTableViewSet{RequiresCountermeasures: true}, nil
	}
	if isProb && len(proj.IntrusionModes) == 0 {
		return &schema.AssessmentTableViewSet{RequiresIntrusionModes: true}, nil
	}
	if !isProb && len(proj.Effects) == 0 {
		return &schema.AssessmentTableViewSet{RequiresEffects: true}, nil
	}
	var cmNameMap map[string]string
	if withCM {
		cmNameMap = make(map[string]string, len(proj.Countermeasures))
		for _, cm := range proj.Countermeasures {
			cmNameMap[cm.ID] = cm.Name
		}
	}

	var tables []schema.AssessmentTable
	if isProb {
		var intrusionMappingMap map[string][]schema.CountermeasureIntrusionMapping
		if withCM {
			intrusionMappingMap = make(map[string][]schema.CountermeasureIntrusionMapping, len(proj.CountermeasureIntrusionMappings))
			for _, mp := range proj.CountermeasureIntrusionMappings {
				intrusionMappingMap[mp.IntrusionModeID] = append(intrusionMappingMap[mp.IntrusionModeID], mp)
			}
		}
		tables = make([]schema.AssessmentTable, 0, len(proj.Attackers))
		for _, atk := range proj.Attackers {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			rows := make([]schema.AssessmentTableRow, 0, len(proj.IntrusionModes))
			for _, m := range proj.IntrusionModes {
				if withCM {
					mappings := intrusionMappingMap[m.ID]
					if len(mappings) > 0 {
						for _, mp := range mappings {
							cmName := cmNameMap[mp.CountermeasureID]
							rawScores := mp.PostProbabilities[atk.ID]
							set := ProcessItemExpertScores(proj.Experts, rawScores)
							rows = append(rows, schema.AssessmentTableRow{
								Name:           m.Name,
								Countermeasure: cmName,
								PerExpert:      set.PerExpert,
								Average:        set.Average,
							})
						}
						continue
					}
					rawScores := m.Probabilities[atk.ID]
					set := ProcessItemExpertScores(proj.Experts, rawScores)
					rows = append(rows, schema.AssessmentTableRow{
						Name:           m.Name,
						Countermeasure: "",
						PerExpert:      set.PerExpert,
						Average:        set.Average,
					})
					continue
				}

				rawScores := m.Probabilities[atk.ID]
				set := ProcessItemExpertScores(proj.Experts, rawScores)
				rows = append(rows, schema.AssessmentTableRow{Name: m.Name, Countermeasure: "", PerExpert: set.PerExpert, Average: set.Average})
			}
			atkName := ""
			if len(proj.Attackers) > 1 {
				atkName = atk.Name
			}

			tables = append(tables, schema.AssessmentTable{
				ItemHeaderKey: "intrusion_mode",
				AttackerName:  atkName,
				IsProb:        true,
				WithCM:        withCM,
				Rows:          rows,
			})
		}
	} else {
		var effectMappingMap map[string][]schema.CountermeasureEffectMapping
		if withCM {
			effectMappingMap = make(map[string][]schema.CountermeasureEffectMapping, len(proj.CountermeasureEffectMappings))
			for _, mp := range proj.CountermeasureEffectMappings {
				effectMappingMap[mp.EffectID] = append(effectMappingMap[mp.EffectID], mp)
			}
		}
		tables = make([]schema.AssessmentTable, 0, len(proj.Targets))
		for _, tgt := range proj.Targets {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			rows := make([]schema.AssessmentTableRow, 0, len(proj.Effects))
			for _, ef := range proj.Effects {
				if withCM {
					mappings := effectMappingMap[ef.ID]
					if len(mappings) > 0 {
						for _, mp := range mappings {
							cmName := cmNameMap[mp.CountermeasureID]
							rawScores := mp.PostSeverities[tgt.ID]
							set := ProcessItemExpertScores(proj.Experts, rawScores)
							rows = append(rows, schema.AssessmentTableRow{
								Name:           ef.Name,
								Countermeasure: cmName,
								PerExpert:      set.PerExpert,
								Average:        set.Average,
							})
						}
						continue
					}
					rawScores := ef.Severities[tgt.ID]
					set := ProcessItemExpertScores(proj.Experts, rawScores)
					rows = append(rows, schema.AssessmentTableRow{
						Name:           ef.Name,
						Countermeasure: "",
						PerExpert:      set.PerExpert,
						Average:        set.Average,
					})
					continue
				}

				rawScores := ef.Severities[tgt.ID]
				set := ProcessItemExpertScores(proj.Experts, rawScores)
				rows = append(rows, schema.AssessmentTableRow{Name: ef.Name, Countermeasure: "", PerExpert: set.PerExpert, Average: set.Average})
			}
			tgtName := ""
			if len(proj.Targets) > 1 {
				tgtName = tgt.Name
			}

			tables = append(tables, schema.AssessmentTable{
				ItemHeaderKey: "effect",
				TargetName:    tgtName,
				IsProb:        false,
				WithCM:        withCM,
				Rows:          rows,
			})
		}
	}
	return &schema.AssessmentTableViewSet{Tables: tables, HasCountermeasures: len(proj.Countermeasures) > 0}, nil
}
