package cli

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"imeca/pkg/controller"
)

func newTestCLI(t *testing.T, input string) (*CLI, *controller.Controller, context.Context) {
	t.Helper()

	origDir, errWd := os.Getwd()
	if errWd != nil {
		t.Fatalf("failed to get working directory: %v", errWd)
	}
	tmpDir := t.TempDir()
	if errChdir := os.Chdir(tmpDir); errChdir != nil {
		t.Fatalf("failed to change working directory: %v", errChdir)
	}
	t.Cleanup(func() {
		if errRestore := os.Chdir(origDir); errRestore != nil {
			t.Errorf("failed to restore working directory: %v", errRestore)
		}
	})

	dbPath := filepath.Join(tmpDir, "test_cli.db")
	ctrl, errCtrl := controller.NewController(dbPath)
	if errCtrl != nil {
		t.Fatalf("failed to create controller: %v", errCtrl)
	}
	t.Cleanup(func() {
		if errClose := ctrl.Close(); errClose != nil {
			t.Errorf("failed to close controller: %v", errClose)
		}
	})

	c, errCLI := NewCLI(ctrl, "test")
	if errCLI != nil {
		t.Fatalf("failed to create CLI: %v", errCLI)
	}
	c.reader = bufio.NewReader(strings.NewReader(input))
	return c, ctrl, context.Background()
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	origStdout := os.Stdout
	r, w, errPipe := os.Pipe()
	if errPipe != nil {
		t.Fatalf("failed to create stdout pipe: %v", errPipe)
	}
	os.Stdout = w

	type readResult struct {
		out string
		err error
	}
	done := make(chan readResult, 1)
	go func() {
		var buf bytes.Buffer
		_, errCopy := io.Copy(&buf, r)
		done <- readResult{out: buf.String(), err: errCopy}
	}()

	wClosed := false
	defer func() {
		os.Stdout = origStdout
		if !wClosed {
			if errClose := w.Close(); errClose != nil {
				t.Errorf("failed to close pipe writer: %v", errClose)
			}
		}
		if errClose := r.Close(); errClose != nil {
			t.Errorf("failed to close pipe reader: %v", errClose)
		}
	}()

	fn()

	wClosed = true
	if errClose := w.Close(); errClose != nil {
		t.Fatalf("failed to close pipe writer: %v", errClose)
	}
	res := <-done
	if res.err != nil {
		t.Fatalf("failed to read captured stdout: %v", res.err)
	}
	return res.out
}

func TestInitProjectFlowInputHandling(t *testing.T) {
	t.Run("InvalidThenQuit", func(t *testing.T) {
		c, _, ctx := newTestCLI(t, "bad\nq\n")
		var proj *controller.ProjectView
		var err error
		out := captureStdout(t, func() {
			proj, err = c.initProjectFlow(ctx)
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proj != nil || !c.closed {
			t.Fatalf("expected nil project and closed=true, got proj=%v closed=%v", proj, c.closed)
		}
		if !strings.Contains(out, c.T("invalid_selection")) {
			t.Fatalf("expected invalid selection message in output, got:\n%s", out)
		}
		if !strings.Contains(out, c.T("exit")) {
			t.Fatalf("expected exit message in output, got:\n%s", out)
		}
	})

	t.Run("EOF", func(t *testing.T) {
		c, _, ctx := newTestCLI(t, "")
		var proj *controller.ProjectView
		var err error
		captureStdout(t, func() {
			proj, err = c.initProjectFlow(ctx)
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proj != nil || !c.closed {
			t.Fatalf("expected nil project and closed=true on EOF, got proj=%v closed=%v", proj, c.closed)
		}
	})

	t.Run("CreateProject", func(t *testing.T) {
		c, _, ctx := newTestCLI(t, "+\nDemo Project\n")
		var proj *controller.ProjectView
		var err error
		captureStdout(t, func() {
			proj, err = c.initProjectFlow(ctx)
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proj == nil || proj.Name != "Demo Project" || c.closed {
			t.Fatalf("expected Demo Project with closed=false, got proj=%v closed=%v", proj, c.closed)
		}
	})
}

func TestManageExpertsFlowAndWeightInput(t *testing.T) {
	t.Run("BackAndExit", func(t *testing.T) {
		cases := []struct {
			name       string
			input      string
			wantClosed bool
		}{
			{name: "Back", input: "0\n", wantClosed: false},
			{name: "ExitUpper", input: "Q\n", wantClosed: true},
			{name: "ExitLower", input: "q\n", wantClosed: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c, ctrl, ctx := newTestCLI(t, tc.input)
				proj, err := ctrl.CreateProject(ctx, "P1")
				if err != nil {
					t.Fatalf("CreateProject failed: %v", err)
				}
				captureStdout(t, func() {
					proj = c.manageExpertsFlow(ctx, proj)
				})
				if c.closed != tc.wantClosed {
					t.Fatalf("closed=%v, want %v", c.closed, tc.wantClosed)
				}
			})
		}
	})

	t.Run("PlusRejectedAsInvalidWeight", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "+\nAlice\n+\n0.5\n0\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}
		out := captureStdout(t, func() {
			proj = c.manageExpertsFlow(ctx, proj)
		})
		if c.closed {
			t.Fatal("expected CLI to remain open after back")
		}
		if len(proj.Experts) != 2 || proj.Experts[1].Name != "Alice" || proj.Experts[1].Weight != 0.5 {
			t.Fatalf("unexpected experts after add: %+v", proj.Experts)
		}
		if !strings.Contains(out, c.T("invalid_selection")) {
			t.Fatalf("expected invalid selection message when '+' entered for weight, got:\n%s", out)
		}
	})

	t.Run("OutOfRangeThenCancelWeight", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "+\nBob\n-0.1\n1.5\n\n0\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}
		out := captureStdout(t, func() {
			proj = c.manageExpertsFlow(ctx, proj)
		})
		if len(proj.Experts) != 1 {
			t.Fatalf("expected cancelled add to leave 1 expert, got %d", len(proj.Experts))
		}
		if strings.Count(out, c.T("invalid_selection")) != 2 {
			t.Fatalf("expected 2 invalid selection messages, got:\n%s", out)
		}
		if !strings.Contains(out, c.T("operation_cancelled")) {
			t.Fatalf("expected cancellation message, got:\n%s", out)
		}
	})
}

func TestCountermeasureMappingsAndSelectFromList(t *testing.T) {
	t.Run("SelectFromListNavigation", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "invalid\n0\n1\nq\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}

		var idx int
		var ok bool
		out := captureStdout(t, func() {
			idx, ok = c.selectFromList(proj, "Title", "Item", []string{"First"})
		})
		if ok || idx != -1 || !strings.Contains(out, c.T("invalid_selection")) {
			t.Fatalf("expected invalid selection failure, got idx=%d ok=%v", idx, ok)
		}

		captureStdout(t, func() {
			idx, ok = c.selectFromList(proj, "Title", "Item", []string{"First"})
		})
		if !ok || idx != 0 {
			t.Fatalf("expected back (0, true), got idx=%d ok=%v", idx, ok)
		}

		captureStdout(t, func() {
			idx, ok = c.selectFromList(proj, "Title", "Item", []string{"First"})
		})
		if !ok || idx != 1 {
			t.Fatalf("expected selection (1, true), got idx=%d ok=%v", idx, ok)
		}

		captureStdout(t, func() {
			idx, ok = c.selectFromList(proj, "Title", "Item", []string{"First"})
		})
		if ok || idx != -1 || !c.closed {
			t.Fatalf("expected quit (-1, false, closed=true), got idx=%d ok=%v closed=%v", idx, ok, c.closed)
		}
	})

	t.Run("MappingsMenuBackAndExit", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "+\n1\n0\n0\n0\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}
		proj, err = ctrl.AddCountermeasure(ctx, proj.ID, "Firewall")
		if err != nil {
			t.Fatalf("AddCountermeasure failed: %v", err)
		}
		proj, err = ctrl.AddIntrusionMode(ctx, proj.ID, controller.IntrusionModeView{Name: "Brute Force"})
		if err != nil {
			t.Fatalf("AddIntrusionMode failed: %v", err)
		}

		captureStdout(t, func() {
			proj = c.manageCountermeasureIntrusionMappingsSubmenu(ctx, proj)
		})
		if c.closed {
			t.Fatal("expected CLI open after back")
		}
		if len(proj.CountermeasureIntrusionMappings) != 0 {
			t.Fatalf("expected no mapping created on back, got %d", len(proj.CountermeasureIntrusionMappings))
		}

		c.reader = bufio.NewReader(strings.NewReader("q\n"))
		captureStdout(t, func() {
			proj = c.manageCountermeasureIntrusionMappingsSubmenu(ctx, proj)
		})
		if !c.closed {
			t.Fatal("expected CLI closed after q")
		}
	})
}

func TestRunBackExitMenuAndExportSubmenu(t *testing.T) {
	t.Run("RunBackExitMenu", func(t *testing.T) {
		c, _, _ := newTestCLI(t, "bad\n0\n")
		out := captureStdout(t, func() {
			c.runBackExitMenu()
		})
		if c.closed {
			t.Fatal("expected CLI open after 0")
		}
		if !strings.Contains(out, c.T("invalid_selection")) {
			t.Fatalf("expected invalid selection message, got:\n%s", out)
		}

		c.reader = bufio.NewReader(strings.NewReader("Q\n"))
		captureStdout(t, func() {
			c.runBackExitMenu()
		})
		if !c.closed {
			t.Fatal("expected CLI closed after Q")
		}
	})

	t.Run("RunExportSubmenu", func(t *testing.T) {
		c, ctrl, _ := newTestCLI(t, "")
		opts := ctrl.GetExportOptions()
		if len(opts) == 0 {
			t.Fatal("expected at least one export option")
		}
		validKey := opts[0].Key

		c.reader = bufio.NewReader(strings.NewReader("bad\n" + validKey + "\n0\n"))
		var calledKey string
		out := captureStdout(t, func() {
			c.runExportSubmenu(func(formatKey string) (string, error) {
				calledKey = formatKey
				return "/tmp/report.out", nil
			})
		})
		if c.closed {
			t.Fatal("expected CLI open after 0")
		}
		if calledKey != validKey {
			t.Fatalf("expected export key %q, got %q", validKey, calledKey)
		}
		if !strings.Contains(out, c.T("invalid_selection")) {
			t.Fatalf("expected invalid selection message, got:\n%s", out)
		}
		if !strings.Contains(out, c.T("report_generated")) || !strings.Contains(out, "/tmp/report.out") {
			t.Fatalf("expected report generated output, got:\n%s", out)
		}

		c.reader = bufio.NewReader(strings.NewReader("q\n"))
		calledKey = ""
		captureStdout(t, func() {
			c.runExportSubmenu(func(formatKey string) (string, error) {
				calledKey = formatKey
				return "", nil
			})
		})
		if !c.closed || calledKey != "" {
			t.Fatalf("expected exit without export, closed=%v calledKey=%q", c.closed, calledKey)
		}
	})
}

func TestScorePromptsAndPrintScoreMatrix(t *testing.T) {
	rows := []scoreRow{
		{ID: "r1", Name: "Attacker 1"},
		{ID: "r2", Name: "Attacker 2"},
	}
	experts := []controller.ExpertView{
		{ID: "e1", Name: "Expert 1", Weight: 1.0},
	}

	t.Run("PromptNewScoresCancelOnEmptyEnter", func(t *testing.T) {
		c, _, _ := newTestCLI(t, "\n")
		var scores map[string]map[string]float64
		var ok bool
		out := captureStdout(t, func() {
			scores, ok = c.promptNewScores("enter_probability", "Mode 1", "attacker", rows, experts, 100)
		})
		if ok || scores != nil || c.closed {
			t.Fatalf("expected cancellation (nil, false, closed=false), got scores=%v ok=%v closed=%v", scores, ok, c.closed)
		}
		if !strings.Contains(out, c.T("press_enter_to_cancel")) || !strings.Contains(out, c.T("operation_cancelled")) {
			t.Fatalf("expected cancel hint and notice, got:\n%s", out)
		}
	})

	t.Run("PromptNewScoresValidationAndSuccess", func(t *testing.T) {
		c, _, _ := newTestCLI(t, "bad\n105\n42\n")
		var scores map[string]map[string]float64
		var ok bool
		out := captureStdout(t, func() {
			scores, ok = c.promptNewScores("enter_probability", "Mode 1", "attacker", rows[:1], experts, 100)
		})
		if !ok || scores["r1"]["e1"] != 42 {
			t.Fatalf("expected score 42, got scores=%v ok=%v", scores, ok)
		}
		if strings.Count(out, c.T("invalid_selection")) != 2 {
			t.Fatalf("expected 2 invalid selection messages, got:\n%s", out)
		}
	})

	t.Run("PromptEditScoresKeepCurrentOnEmptyEnter", func(t *testing.T) {
		c, _, _ := newTestCLI(t, "\n75\n")
		current := map[string]map[string]float64{
			"r1": {"e1": 50},
		}
		var scores map[string]map[string]float64
		var ok bool
		captureStdout(t, func() {
			scores, ok = c.promptEditScores("Probability", "Mode 1", "attacker", rows, experts, current, 100)
		})
		if !ok || c.closed {
			t.Fatalf("expected ok=true and closed=false, got ok=%v closed=%v", ok, c.closed)
		}
		if scores["r1"]["e1"] != 50 {
			t.Fatalf("expected kept score 50, got %v", scores["r1"]["e1"])
		}
		if scores["r2"]["e1"] != 75 {
			t.Fatalf("expected updated score 75, got %v", scores["r2"]["e1"])
		}
	})

	t.Run("PrintScoreMatrixSingleAndMultiRow", func(t *testing.T) {
		c, _, _ := newTestCLI(t, "")
		data := map[string]map[string]float64{
			"r1": {"e1": 50},
		}
		getScore := func(rowID, expID string) (float64, bool) {
			sc, has := data[rowID][expID]
			return sc, has
		}

		outSingle := captureStdout(t, func() {
			c.printScoreMatrix("Probability", rows[:1], experts, getScore)
		})
		if !strings.Contains(outSingle, "50.00") {
			t.Fatalf("expected single-row score 50.00, got:\n%s", outSingle)
		}

		outMulti := captureStdout(t, func() {
			c.printScoreMatrix("Probability", rows, experts, getScore)
		})
		if !strings.Contains(outMulti, "Attacker 1") || !strings.Contains(outMulti, "Attacker 2") || !strings.Contains(outMulti, "-") {
			t.Fatalf("expected multi-row score matrix with '-', got:\n%s", outMulti)
		}
	})
}

func TestProjectNameDuplicateChecks(t *testing.T) {
	t.Run("InitProjectFlowDuplicate", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "+\n alpha \n+\nGamma\n")
		if _, err := ctrl.CreateProject(ctx, "Alpha"); err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}

		var proj *controller.ProjectView
		var err error
		out := captureStdout(t, func() {
			proj, err = c.initProjectFlow(ctx)
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proj == nil || proj.Name != "Gamma" {
			t.Fatalf("expected created project Gamma, got %v", proj)
		}
		if !strings.Contains(out, c.T("already_exists")) {
			t.Fatalf("expected duplicate project notice, got:\n%s", out)
		}
	})

	t.Run("EditProjectNameFlowDuplicateAndSelf", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "Alpha\n")
		if _, err := ctrl.CreateProject(ctx, "Alpha"); err != nil {
			t.Fatalf("CreateProject Alpha failed: %v", err)
		}
		projBeta, err := ctrl.CreateProject(ctx, "Beta")
		if err != nil {
			t.Fatalf("CreateProject Beta failed: %v", err)
		}

		outDup := captureStdout(t, func() {
			projBeta = c.editProjectNameFlow(ctx, projBeta)
		})
		if projBeta.Name != "Beta" || !strings.Contains(outDup, c.T("already_exists")) {
			t.Fatalf("expected duplicate rejection keeping Beta, got name=%q out:\n%s", projBeta.Name, outDup)
		}

		c.reader = bufio.NewReader(strings.NewReader("Beta\n"))
		outSelf := captureStdout(t, func() {
			projBeta = c.editProjectNameFlow(ctx, projBeta)
		})
		if strings.Contains(outSelf, c.T("already_exists")) || !strings.Contains(outSelf, c.T("updated_success")) {
			t.Fatalf("expected keeping own name to succeed without duplicate error, got:\n%s", outSelf)
		}

		c.reader = bufio.NewReader(strings.NewReader("Beta Updated\n"))
		captureStdout(t, func() {
			projBeta = c.editProjectNameFlow(ctx, projBeta)
		})
		if projBeta.Name != "Beta Updated" {
			t.Fatalf("expected updated name 'Beta Updated', got %q", projBeta.Name)
		}
	})
}

func TestScoreLookupAndBreadcrumbFlows(t *testing.T) {
	t.Run("AppendSectionDoesNotMutateBase", func(t *testing.T) {
		base := make([]string, 2, 4)
		base[0] = "Main"
		base[1] = "Sub"
		derived := appendSection(base, "Leaf")
		if len(base) != 2 || base[0] != "Main" || base[1] != "Sub" {
			t.Fatalf("base slice mutated: %v", base)
		}
		if len(derived) != 3 || derived[0] != "Main" || derived[1] != "Sub" || derived[2] != "Leaf" {
			t.Fatalf("unexpected derived slice: %v", derived)
		}
	})

	t.Run("NamedEntitiesBreadcrumbs", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "3\n+\n\n1\n1\n\n-\n\n0\n-\n\n0\n0\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}

		out := captureStdout(t, func() {
			proj = c.manageAdditionalParametersFlow(ctx, proj)
		})
		if c.closed {
			t.Fatal("expected CLI open after back navigation")
		}
		expectedPaths := []string{
			"Project > Additional Parameters > Attackers > Add Attacker",
			"Project > Additional Parameters > Attackers > Edit Attacker",
			"Project > Additional Parameters > Attackers > Edit Attacker Name",
			"Project > Additional Parameters > Attackers > Delete Attacker",
			"Project > Additional Parameters > Attackers > Clear ALL Attackers",
		}
		for _, want := range expectedPaths {
			if !strings.Contains(out, want) {
				t.Fatalf("expected breadcrumb %q in output:\n%s", want, out)
			}
		}
	})

	t.Run("ScoreLookupAndMappingBreadcrumbs", func(t *testing.T) {
		c, ctrl, ctx := newTestCLI(t, "1\n1\n0\n-\n\n0\n0\n")
		proj, err := ctrl.CreateProject(ctx, "P1")
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}
		proj, err = ctrl.AddExpert(ctx, proj.ID, "Expert 2", 0.5)
		if err != nil {
			t.Fatalf("AddExpert failed: %v", err)
		}
		proj, err = ctrl.AddIntrusionMode(ctx, proj.ID, controller.IntrusionModeView{
			Name: "Phishing",
			Probabilities: map[string]map[string]float64{
				proj.Attackers[0].ID: {proj.Experts[0].ID: 42.5},
			},
		})
		if err != nil {
			t.Fatalf("AddIntrusionMode failed: %v", err)
		}

		outMode := captureStdout(t, func() {
			proj = c.manageIntrusionModesAndEffectsFlow(ctx, proj)
		})
		if c.closed {
			t.Fatal("expected CLI open after back")
		}
		if !strings.Contains(outMode, "42.50 | -") {
			t.Fatalf("expected current score '42.50 | -' in mode output:\n%s", outMode)
		}
		if !strings.Contains(outMode, "Project > Intrusion Modes & Effects > Intrusion Modes > Clear ALL Intrusion Modes") {
			t.Fatalf("expected clear intrusion modes breadcrumb, got:\n%s", outMode)
		}

		proj, err = ctrl.AddCountermeasure(ctx, proj.ID, "Firewall")
		if err != nil {
			t.Fatalf("AddCountermeasure failed: %v", err)
		}
		proj, err = ctrl.AddCountermeasureIntrusionMapping(
			ctx,
			proj.ID,
			proj.Countermeasures[0].ID,
			proj.IntrusionModes[0].ID,
			map[string]map[string]float64{
				proj.Attackers[0].ID: {proj.Experts[0].ID: 15.0},
			},
		)
		if err != nil {
			t.Fatalf("AddCountermeasureIntrusionMapping failed: %v", err)
		}

		c.reader = bufio.NewReader(strings.NewReader("1\n-\n\n0\n-\n\n0\n"))
		outMap := captureStdout(t, func() {
			proj = c.manageCountermeasureIntrusionMappingsSubmenu(ctx, proj)
		})
		if c.closed {
			t.Fatal("expected CLI open after mapping back")
		}
		if !strings.Contains(outMap, "15.00 | -") {
			t.Fatalf("expected mapping score '15.00 | -' in output:\n%s", outMap)
		}
		expectedMapPaths := []string{
			"Project > Countermeasures > Intrusion Mode Mappings > Firewall -> Phishing",
			"Project > Countermeasures > Intrusion Mode Mappings > Delete Mapping",
			"Project > Countermeasures > Intrusion Mode Mappings > Clear ALL Intrusion Mode Mappings",
		}
		for _, want := range expectedMapPaths {
			if !strings.Contains(outMap, want) {
				t.Fatalf("expected breadcrumb %q in output:\n%s", want, outMap)
			}
		}
	})
}
