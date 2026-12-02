package controller_test

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"imeca/pkg/controller"
)

func newTestController(t *testing.T) (*controller.Controller, context.Context, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_master.db")
	ctrl, err := controller.NewController(dbPath)
	if err != nil {
		t.Fatalf("failed to initialize test controller: %v", err)
	}
	ctx := context.Background()
	return ctrl, ctx, dbPath
}

func TestProjectWorkflow(t *testing.T) {
	ctrl, ctx, dbPath := newTestController(t)
	defer func() {
		if err := ctrl.Close(); err != nil {
			t.Fatalf("failed to close test controller: %v", err)
		}
	}()

	proj, err := ctrl.CreateProject(ctx, "Automated Security Assessment")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	if proj.ID == "" {
		t.Fatal("expected non-empty project ID")
	}
	if len(proj.Experts) != 1 || len(proj.Attackers) != 1 || len(proj.Targets) != 1 {
		t.Fatalf("unexpected initial entity counts: experts=%d, attackers=%d, targets=%d",
			len(proj.Experts), len(proj.Attackers), len(proj.Targets))
	}

	initialExpertID := proj.Experts[0].ID
	initialAttackerID := proj.Attackers[0].ID
	initialTargetID := proj.Targets[0].ID

	t.Run("PreventDeletionOfSoleEntities", func(t *testing.T) {
		if _, err := ctrl.RemoveExpert(ctx, proj.ID, initialExpertID); err == nil {
			t.Fatal("expected error when removing the only expert, got nil")
		}
		if _, err := ctrl.RemoveAttacker(ctx, proj.ID, initialAttackerID); err == nil {
			t.Fatal("expected error when removing the only attacker, got nil")
		}
		if _, err := ctrl.RemoveTarget(ctx, proj.ID, initialTargetID); err == nil {
			t.Fatal("expected error when removing the only target, got nil")
		}

		current, errGet := ctrl.GetProject(ctx, proj.ID)
		if errGet != nil {
			t.Fatalf("GetProject failed: %v", errGet)
		}
		if len(current.Experts) != 1 || len(current.Attackers) != 1 || len(current.Targets) != 1 {
			t.Fatalf("entities count modified after failed deletions: experts=%d, attackers=%d, targets=%d",
				len(current.Experts), len(current.Attackers), len(current.Targets))
		}
	})

	var secondaryExpertID, secondaryAttackerID, secondaryTargetID string

	t.Run("CreateEntitiesLifecycle", func(t *testing.T) {
		p1, errExp := ctrl.AddExpert(ctx, proj.ID, "Secondary Expert", 2.0)
		if errExp != nil {
			t.Fatalf("AddExpert failed: %v", errExp)
		}
		if len(p1.Experts) != 2 {
			t.Fatalf("expected 2 experts, got %d", len(p1.Experts))
		}
		for _, e := range p1.Experts {
			if e.ID != initialExpertID {
				secondaryExpertID = e.ID
				break
			}
		}

		p2, errAtk := ctrl.AddAttacker(ctx, proj.ID, "Secondary Attacker")
		if errAtk != nil {
			t.Fatalf("AddAttacker failed: %v", errAtk)
		}
		if len(p2.Attackers) != 2 {
			t.Fatalf("expected 2 attackers, got %d", len(p2.Attackers))
		}
		for _, a := range p2.Attackers {
			if a.ID != initialAttackerID {
				secondaryAttackerID = a.ID
				break
			}
		}

		p3, errTgt := ctrl.AddTarget(ctx, proj.ID, "Secondary Target")
		if errTgt != nil {
			t.Fatalf("AddTarget failed: %v", errTgt)
		}
		if len(p3.Targets) != 2 {
			t.Fatalf("expected 2 targets, got %d", len(p3.Targets))
		}
		for _, tr := range p3.Targets {
			if tr.ID != initialTargetID {
				secondaryTargetID = tr.ID
				break
			}
		}
	})

	t.Run("RemoveCreatedEntitiesLifecycle", func(t *testing.T) {
		p1, errExp := ctrl.RemoveExpert(ctx, proj.ID, secondaryExpertID)
		if errExp != nil {
			t.Fatalf("RemoveExpert failed: %v", errExp)
		}
		if len(p1.Experts) != 1 {
			t.Fatalf("expected 1 expert remaining, got %d", len(p1.Experts))
		}

		p2, errAtk := ctrl.RemoveAttacker(ctx, proj.ID, secondaryAttackerID)
		if errAtk != nil {
			t.Fatalf("RemoveAttacker failed: %v", errAtk)
		}
		if len(p2.Attackers) != 1 {
			t.Fatalf("expected 1 attacker remaining, got %d", len(p2.Attackers))
		}

		p3, errTgt := ctrl.RemoveTarget(ctx, proj.ID, secondaryTargetID)
		if errTgt != nil {
			t.Fatalf("RemoveTarget failed: %v", errTgt)
		}
		if len(p3.Targets) != 1 {
			t.Fatalf("expected 1 target remaining, got %d", len(p3.Targets))
		}
	})

	var modeID, effectID, cmID string

	t.Run("ProjectComponentsAndMatrixCalculation", func(t *testing.T) {
		pMode, errMode := ctrl.AddIntrusionMode(ctx, proj.ID, controller.IntrusionModeView{
			Name: "SQL Injection",
			Probabilities: map[string]map[string]float64{
				initialAttackerID: {
					initialExpertID: 50.0,
				},
			},
		})
		if errMode != nil {
			t.Fatalf("AddIntrusionMode failed: %v", errMode)
		}
		if len(pMode.IntrusionModes) != 1 {
			t.Fatalf("expected 1 intrusion mode, got %d", len(pMode.IntrusionModes))
		}
		modeID = pMode.IntrusionModes[0].ID

		pEff, errEff := ctrl.AddEffect(ctx, proj.ID, controller.EffectView{
			Name: "Data Exfiltration",
			Severities: map[string]map[string]float64{
				initialTargetID: {
					initialExpertID: 75.0,
				},
			},
		})
		if errEff != nil {
			t.Fatalf("AddEffect failed: %v", errEff)
		}
		if len(pEff.Effects) != 1 {
			t.Fatalf("expected 1 effect, got %d", len(pEff.Effects))
		}
		effectID = pEff.Effects[0].ID

		pMap, errMap := ctrl.AddMapping(ctx, proj.ID, modeID, effectID)
		if errMap != nil {
			t.Fatalf("AddMapping failed: %v", errMap)
		}
		if len(pMap.IntrusionEffectMappings) != 1 {
			t.Fatalf("expected 1 mapping, got %d", len(pMap.IntrusionEffectMappings))
		}

		pCM, errCM := ctrl.AddCountermeasure(ctx, proj.ID, "Web Application Firewall")
		if errCM != nil {
			t.Fatalf("AddCountermeasure failed: %v", errCM)
		}
		if len(pCM.Countermeasures) != 1 {
			t.Fatalf("expected 1 countermeasure, got %d", len(pCM.Countermeasures))
		}
		cmID = pCM.Countermeasures[0].ID

		pCMMap, errCMMap := ctrl.AddCountermeasureIntrusionMapping(ctx, proj.ID, cmID, modeID, map[string]map[string]float64{
			initialAttackerID: {
				initialExpertID: 10.0,
			},
		})
		if errCMMap != nil {
			t.Fatalf("AddCountermeasureIntrusionMapping failed: %v", errCMMap)
		}
		if len(pCMMap.CountermeasureIntrusionMappings) != 1 {
			t.Fatalf("expected 1 countermeasure mapping, got %d", len(pCMMap.CountermeasureIntrusionMappings))
		}

		grid, errGrid := ctrl.GetMatrixGrid(ctx, proj.ID)
		if errGrid != nil {
			t.Fatalf("GetMatrixGrid failed: %v", errGrid)
		}
		if grid == nil {
			t.Fatal("expected non-nil matrix grid")
		}
		if grid.Size != 3 {
			t.Fatalf("expected grid size 3, got %d", grid.Size)
		}
	})

	t.Run("PersistenceAcrossReload", func(t *testing.T) {
		ctrlReloaded, errOpen := controller.NewController(dbPath)
		if errOpen != nil {
			t.Fatalf("failed to open reloaded controller: %v", errOpen)
		}
		defer func() {
			if errClose := ctrlReloaded.Close(); errClose != nil {
				t.Fatalf("failed to close reloaded controller: %v", errClose)
			}
		}()

		loaded, errGet := ctrlReloaded.GetProject(ctx, proj.ID)
		if errGet != nil {
			t.Fatalf("GetProject after reload failed: %v", errGet)
		}
		if loaded.Name != proj.Name {
			t.Fatalf("expected project name %q, got %q", proj.Name, loaded.Name)
		}
		if len(loaded.IntrusionModes) != 1 || len(loaded.Effects) != 1 || len(loaded.Countermeasures) != 1 {
			t.Fatalf("data mismatch after reload: modes=%d, effects=%d, cms=%d",
				len(loaded.IntrusionModes), len(loaded.Effects), len(loaded.Countermeasures))
		}

		projects, errList := ctrlReloaded.ListProjects(ctx)
		if errList != nil {
			t.Fatalf("ListProjects failed: %v", errList)
		}
		if len(projects) == 0 {
			t.Fatal("expected at least 1 project in ListProjects")
		}

		if errDel := ctrlReloaded.DeleteProject(ctx, proj.ID); errDel != nil {
			t.Fatalf("DeleteProject failed: %v", errDel)
		}

		if _, errNotFound := ctrlReloaded.GetProject(ctx, proj.ID); errNotFound == nil {
			t.Fatal("expected error after project deletion, got nil")
		}
	})
}

func TestWeightedAverageCalculation(t *testing.T) {
	ctrl, ctx, _ := newTestController(t)
	defer func() {
		if err := ctrl.Close(); err != nil {
			t.Fatalf("failed to close test controller: %v", err)
		}
	}()

	proj, err := ctrl.CreateProject(ctx, "Golden Calculation Project")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	exp1ID := proj.Experts[0].ID
	atkID := proj.Attackers[0].ID
	tgtID := proj.Targets[0].ID

	pWithExp, errExp := ctrl.AddExpert(ctx, proj.ID, "Lead Evaluator", 3.0)
	if errExp != nil {
		t.Fatalf("AddExpert failed: %v", errExp)
	}
	var exp2ID string
	for _, e := range pWithExp.Experts {
		if e.ID != exp1ID {
			exp2ID = e.ID
			break
		}
	}
	if exp2ID == "" {
		t.Fatal("failed to find added second expert")
	}

	pMode, errMode := ctrl.AddIntrusionMode(ctx, proj.ID, controller.IntrusionModeView{
		Name: "Credential Dumping",
		Probabilities: map[string]map[string]float64{
			atkID: {
				exp1ID: 20.0,
				exp2ID: 60.0,
			},
		},
	})
	if errMode != nil {
		t.Fatalf("AddIntrusionMode failed: %v", errMode)
	}
	modeID := pMode.IntrusionModes[0].ID

	pEff, errEff := ctrl.AddEffect(ctx, proj.ID, controller.EffectView{
		Name: "Full Domain Compromise",
		Severities: map[string]map[string]float64{
			tgtID: {
				exp1ID: 30.0,
				exp2ID: 70.0,
			},
		},
	})
	if errEff != nil {
		t.Fatalf("AddEffect failed: %v", errEff)
	}
	effectID := pEff.Effects[0].ID

	if _, errMap := ctrl.AddMapping(ctx, proj.ID, modeID, effectID); errMap != nil {
		t.Fatalf("AddMapping failed: %v", errMap)
	}

	t.Run("VerifyWeightedAverageProbabilities", func(t *testing.T) {
		viewSet, errView := ctrl.GetAssessmentTables(ctx, proj.ID, "mode", false)
		if errView != nil {
			t.Fatalf("GetAssessmentTables for mode failed: %v", errView)
		}
		if viewSet == nil || len(viewSet.Tables) == 0 {
			t.Fatal("expected non-empty assessment tables for mode")
		}
		table := viewSet.Tables[0]
		if len(table.Rows) == 0 {
			t.Fatal("expected at least one row in mode assessment table")
		}
		const expectedProb = 50.0
		if math.Abs(table.Rows[0].Average.Value-expectedProb) > 1e-4 {
			t.Fatalf("expected weighted average probability %.2f, got %.2f", expectedProb, table.Rows[0].Average.Value)
		}
		if table.Rows[0].Average.Formatted != "50.00" {
			t.Fatalf("expected formatted probability '50.00', got %q", table.Rows[0].Average.Formatted)
		}
	})

	t.Run("VerifyWeightedAverageSeverities", func(t *testing.T) {
		viewSet, errView := ctrl.GetAssessmentTables(ctx, proj.ID, "effect", false)
		if errView != nil {
			t.Fatalf("GetAssessmentTables for effect failed: %v", errView)
		}
		if viewSet == nil || len(viewSet.Tables) == 0 {
			t.Fatal("expected non-empty assessment tables for effect")
		}
		table := viewSet.Tables[0]
		if len(table.Rows) == 0 {
			t.Fatal("expected at least one row in effect assessment table")
		}
		const expectedSev = 60.0
		if math.Abs(table.Rows[0].Average.Value-expectedSev) > 1e-4 {
			t.Fatalf("expected weighted average severity %.2f, got %.2f", expectedSev, table.Rows[0].Average.Value)
		}
		if table.Rows[0].Average.Formatted != "60.00" {
			t.Fatalf("expected formatted severity '60.00', got %q", table.Rows[0].Average.Formatted)
		}
	})

	t.Run("VerifyCriticalityMatrixGridCoordinates", func(t *testing.T) {
		grid, errGrid := ctrl.GetMatrixGrid(ctx, proj.ID)
		if errGrid != nil {
			t.Fatalf("GetMatrixGrid failed: %v", errGrid)
		}
		if grid == nil || grid.Size != 3 {
			t.Fatalf("expected valid grid of size 3, got %+v", grid)
		}
		targetCell := grid.Cells[1][1]
		if len(targetCell.PreItems) == 0 {
			t.Fatalf("expected cell (2, 2) to contain calculated item, got 0 items")
		}
	})
}

func TestScaleRescaling(t *testing.T) {
	ctrl, ctx, _ := newTestController(t)
	defer func() {
		if err := ctrl.Close(); err != nil {
			t.Fatalf("failed to close test controller: %v", err)
		}
	}()

	proj, err := ctrl.CreateProject(ctx, "Rescaling Test Project")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	expID := proj.Experts[0].ID
	atkID := proj.Attackers[0].ID
	tgtID := proj.Targets[0].ID

	_, errMode := ctrl.AddIntrusionMode(ctx, proj.ID, controller.IntrusionModeView{
		Name: "Reconnaissance",
		Probabilities: map[string]map[string]float64{
			atkID: {
				expID: 50.0,
			},
		},
	})
	if errMode != nil {
		t.Fatalf("AddIntrusionMode failed: %v", errMode)
	}

	_, errEff := ctrl.AddEffect(ctx, proj.ID, controller.EffectView{
		Name: "Service Degradation",
		Severities: map[string]map[string]float64{
			tgtID: {
				expID: 80.0,
			},
		},
	})
	if errEff != nil {
		t.Fatalf("AddEffect failed: %v", errEff)
	}

	t.Run("RescaleDownTo10", func(t *testing.T) {
		pRescaled, errScale := ctrl.SetMaxScale(ctx, proj.ID, 10.0)
		if errScale != nil {
			t.Fatalf("SetMaxScale to 10.0 failed: %v", errScale)
		}
		if math.Abs(pRescaled.MaxScale-10.0) > 1e-4 {
			t.Fatalf("expected MaxScale 10.0, got %f", pRescaled.MaxScale)
		}

		modeScore := pRescaled.IntrusionModes[0].Probabilities[atkID][expID]
		if math.Abs(modeScore-5.0) > 1e-4 {
			t.Fatalf("expected rescaled probability 5.0, got %f", modeScore)
		}

		effScore := pRescaled.Effects[0].Severities[tgtID][expID]
		if math.Abs(effScore-8.0) > 1e-4 {
			t.Fatalf("expected rescaled severity 8.0, got %f", effScore)
		}
	})

	t.Run("RejectInvalidScale", func(t *testing.T) {
		if _, err := ctrl.SetMaxScale(ctx, proj.ID, 0.0); err == nil {
			t.Fatal("expected error for scale 0.0, got nil")
		}
		if _, err := ctrl.SetMaxScale(ctx, proj.ID, -20.0); err == nil {
			t.Fatal("expected error for negative scale -20.0, got nil")
		}
	})
}

func TestConfigurationAndParameterBounds(t *testing.T) {
	ctrl, ctx, _ := newTestController(t)
	defer func() {
		if err := ctrl.Close(); err != nil {
			t.Fatalf("failed to close test controller: %v", err)
		}
	}()

	proj, err := ctrl.CreateProject(ctx, "Configuration Bounds Project")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	t.Run("ExpertWeightBoundsAndDefaults", func(t *testing.T) {
		pNeg, errNeg := ctrl.AddExpert(ctx, proj.ID, "Negative Weight Expert", -2.5)
		if errNeg != nil {
			t.Fatalf("AddExpert failed: %v", errNeg)
		}
		var foundNeg *controller.ExpertView
		for i := range pNeg.Experts {
			if pNeg.Experts[i].Name == "Negative Weight Expert" {
				foundNeg = &pNeg.Experts[i]
				break
			}
		}
		if foundNeg == nil {
			t.Fatal("expected created expert in project view")
		}
		if math.Abs(foundNeg.Weight-1.0) > 1e-4 {
			t.Fatalf("expected negative weight to normalize to 1.0, got %f", foundNeg.Weight)
		}

		pPos, errPos := ctrl.AddExpert(ctx, proj.ID, "Weighted Expert", 2.5)
		if errPos != nil {
			t.Fatalf("AddExpert failed: %v", errPos)
		}
		var foundPos *controller.ExpertView
		for i := range pPos.Experts {
			if pPos.Experts[i].Name == "Weighted Expert" {
				foundPos = &pPos.Experts[i]
				break
			}
		}
		if foundPos == nil {
			t.Fatal("expected created expert in project view")
		}
		if math.Abs(foundPos.Weight-2.5) > 1e-4 {
			t.Fatalf("expected weight 2.5, got %f", foundPos.Weight)
		}
	})

	t.Run("MatrixSizeBounds", func(t *testing.T) {
		if _, err := ctrl.SetMatrixSize(ctx, proj.ID, 1); err == nil {
			t.Fatal("expected error for matrix size 1, got nil")
		}
		if _, err := ctrl.SetMatrixSize(ctx, proj.ID, 0); err == nil {
			t.Fatal("expected error for matrix size 0, got nil")
		}
		if _, err := ctrl.SetMatrixSize(ctx, proj.ID, -4); err == nil {
			t.Fatal("expected error for negative matrix size, got nil")
		}

		pValid, errValid := ctrl.SetMatrixSize(ctx, proj.ID, 5)
		if errValid != nil {
			t.Fatalf("SetMatrixSize 5 failed: %v", errValid)
		}
		if pValid.MatrixSize != 5 {
			t.Fatalf("expected matrix size 5, got %d", pValid.MatrixSize)
		}
	})
}
