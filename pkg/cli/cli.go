// Package cli provides the terminal user interface.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"imeca/pkg/controller"
	"imeca/pkg/lang"
)

const (
	defaultLang = "en"

	targetFull   = "full"
	targetMatrix = "matrix"
	targetMode   = "mode"
	targetEffect = "effect"
)

const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
	colorRed    = "\033[1;31m"
	colorGreen  = "\033[1;32m"
	colorYellow = "\033[1;33m"
	colorCyan   = "\033[1;36m"
	colorWhite  = "\033[1;37m"
	bgGreen     = "\033[42;30m"
)

// CLI handles user interactions in the terminal interface layer, communicating exclusively with the Controller.
type CLI struct {
	ctrl    *controller.Controller
	reader  *bufio.Reader
	lang    *lang.Manager
	version string
	closed  bool
}

// NewCLI constructs a new CLI interface handler.
func NewCLI(ctrl *controller.Controller, version string) (*CLI, error) {
	langMgr, errLang := lang.NewManager(defaultLang)
	if errLang != nil {
		return nil, errLang
	}
	if version == "" {
		version = "dev"
	}
	return &CLI{
		ctrl:    ctrl,
		reader:  bufio.NewReader(os.Stdin),
		lang:    langMgr,
		version: version,
	}, nil
}

// T returns localized translation using the CLI's localization manager.
func (c *CLI) T(key string, args ...any) string {
	return c.lang.T(key, args...)
}

// Run starts the main application loop.
func (c *CLI) Run(ctx context.Context) error {
	c.printBanner()

	for !c.closed {
		if errCtx := ctx.Err(); errCtx != nil {
			return errCtx
		}
		proj, err := c.initProjectFlow(ctx)
		if err != nil {
			return err
		}
		if proj == nil || c.closed {
			return nil
		}

		inProject := true
		for inProject && !c.closed {
			if errCtx := ctx.Err(); errCtx != nil {
				return errCtx
			}
			opts := []menuOption{
				{Key: "1", Label: c.T("intrusion_modes_and_effects")},
				{Key: "2", Label: fmt.Sprintf("%s (%d)", c.T("countermeasures"), len(proj.Countermeasures))},
				{Key: "3", Label: c.T("results_reports")},
				{Key: "4", Label: c.T("additional_parameters")},
				{Key: "-", Label: c.T("delete") + " " + c.T("project")},
			}
			choiceStr, ok := c.showMenu(proj, opts, c.T("main_menu"))
			if !ok {
				if c.closed {
					return nil
				}
				continue
			}

			switch choiceStr {
			case "1":
				proj = c.manageIntrusionModesAndEffectsFlow(ctx, proj)
			case "2":
				proj = c.manageCountermeasuresFlow(ctx, proj)
			case "3":
				c.resultsAndExportFlow(ctx, proj)
			case "4":
				proj = c.manageAdditionalParametersFlow(ctx, proj)
			case "-":
				if c.confirmDeleteInContext(proj, proj.Name, c.T("confirm_delete_project"), c.T("main_menu"), c.T("delete")+" "+c.T("project")) {
					errDel := c.ctrl.DeleteProject(ctx, proj.ID)
					if errDel != nil {
						fmt.Printf("  "+colorRed+"%v\n"+colorReset, errDel)
					} else {
						fmt.Println("  " + colorGreen + c.T("project") + " " + c.T("deleted_success") + colorReset)
						inProject = false
					}
				}
			case "0":
				inProject = false
			}
		}
	}
	return nil
}

func (c *CLI) printBanner() {
	fmt.Println(colorCyan + colorBold + `
┌─────────────────────────────────────────────────────────────┐
│            ██╗███╗   ███╗███████╗██████╗ █████╗             │
│            ██║████╗ ████║██╔════╝██╔════╝██╔══██╗           │
│            ██║██╔████╔██║█████╗  ██║     ███████║           │
│            ██║██║╚██╔╝██║██╔══╝  ██║     ██╔══██║           │
│            ██║██║ ╚═╝ ██║███████╗╚██████╗██║  ██║           │
│            ╚═╝╚═╝     ╚═╝╚══════╝ ╚═════╝╚═╝  ╚═╝           │
│                                                             │
│` + colorBold + colorCyan + centerText(c.T("app_name"), 61) + colorReset + colorCyan + `│
│` + colorDim + centerText(c.T("app_subtitle"), 61) + colorReset + colorCyan + `│
│` + colorDim + centerText(c.version, 61) + colorReset + colorCyan + `│
└─────────────────────────────────────────────────────────────┘` + colorReset)
}

func (c *CLI) printProjectHeader(proj *controller.ProjectView) {
	if proj == nil {
		return
	}
	displayName := truncRunes(proj.Name, 44)

	fmt.Println("  " + colorDim + strings.Repeat("─", 16) + colorReset)
	fmt.Print("\n  " + colorDim + "[" + c.T("active_project") + ": " + colorReset)
	fmt.Print(colorBold + displayName + colorReset)
	fmt.Println(colorDim + "]" + colorReset)
}

func (c *CLI) printMenuPath(proj *controller.ProjectView, sections ...string) {
	if proj == nil {
		c.printProjectsPath(sections...)
		return
	}
	c.printProjectHeader(proj)
	if len(sections) == 0 {
		fmt.Println()
		return
	}
	fmt.Println("  " + colorCyan + colorBold + strings.Join(sections, " > ") + colorReset)
	fmt.Println()
}

func (c *CLI) printProjectsPath(sections ...string) {
	root := c.T("projects")
	fmt.Print("\n  " + colorDim + "[" + colorReset + colorBold + root + colorReset + colorDim + "]" + colorReset + "\n")

	if len(sections) == 0 {
		fmt.Println()
		return
	}
	if len(sections) == 1 {
		fmt.Println("  " + colorCyan + colorBold + sections[0] + colorReset)
		fmt.Println()
		return
	}

	path := append([]string{root}, sections...)
	fmt.Println("  " + colorCyan + colorBold + strings.Join(path, " > ") + colorReset)
	fmt.Println()
}

func (c *CLI) initProjectFlow(ctx context.Context) (*controller.ProjectView, error) {
	for !c.closed {
		if errCtx := ctx.Err(); errCtx != nil {
			return nil, errCtx
		}
		projects, err := c.ctrl.ListProjects(ctx)
		if err != nil {
			if errCtx := ctx.Err(); errCtx != nil {
				return nil, errCtx
			}
			fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			projects = []*controller.ProjectView{}
		}

		opts := make([]menuOption, 0, len(projects)+2)
		opts = append(opts, menuOption{Key: "+", Label: c.T("new_project")})
		for i, p := range projects {
			key := strconv.Itoa(i + 1)
			lbl := fmt.Sprintf("%s%s%s "+colorDim+"(%s: %s)"+colorReset,
				colorBold, p.Name, colorReset, c.T("created"), p.CreatedAt.Format("2006-01-02 15:04"))
			opts = append(opts, menuOption{Key: key, Label: lbl})
		}
		opts = append(opts, menuOption{Key: "q", Label: c.T("exit")})

		key, ok := c.showMenu(nil, opts, c.T("select_project"))
		if !ok {
			if c.closed {
				return nil, nil
			}
			continue
		}

		if key == "+" {
			c.printProjectsPath(c.T("new_project"))
			fmt.Print("  " + c.T("enter_project_name") + " " + c.T("press_enter_to_cancel") + ": ")
			name := c.readString()
			if c.closed {
				return nil, nil
			}
			if name == "" {
				c.printCancelled()
				continue
			}
			if hasDuplicateName(projects, name, "", projectName, nil) {
				fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T("project"), name, c.T("already_exists"))
				continue
			}
			proj, errCreate := c.ctrl.CreateProject(ctx, name)
			if errCreate != nil {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, errCreate)
				continue
			}
			fmt.Printf("  "+colorGreen+colorBold+"%s '%s' %s\n"+colorReset, c.T("project"), proj.Name, c.T("added_success"))
			return proj, nil
		} else {
			choice, err := strconv.Atoi(key)
			if err != nil || choice-1 < 0 || choice-1 >= len(projects) {
				continue
			}
			return projects[choice-1], nil
		}
	}
	return nil, nil
}

func (c *CLI) editProjectNameFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	newName, ok := c.promptForNewName(
		proj,
		proj.Name,
		"enter_new_project_name",
		c.T("main_menu"),
		c.T("additional_parameters"),
		c.T("edit")+" "+c.T("project_name"),
	)
	if !ok {
		return proj
	}

	projects, errProjects := c.ctrl.ListProjects(ctx)
	if errProjects != nil {
		fmt.Printf("  "+colorRed+"%v\n"+colorReset, errProjects)
		return proj
	}
	if hasDuplicateName(projects, newName, proj.ID, projectName, func(p *controller.ProjectView) string {
		if p == nil {
			return ""
		}
		return p.ID
	}) {
		fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T("project"), newName, c.T("already_exists"))
		return proj
	}

	p, err := c.ctrl.UpdateProjectName(ctx, proj.ID, newName)
	if err != nil {
		fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
		return proj
	}
	fmt.Println("  " + colorGreen + c.T("project_name") + " " + c.T("updated_success") + colorReset)
	return p
}

func (c *CLI) manageExpertsFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	for !c.closed {
		opts := make([]menuOption, 0, len(proj.Experts)+3)
		opts = append(opts, menuOption{Key: "+", Label: c.T("add") + " " + c.T("expert")})
		for i, exp := range proj.Experts {
			key := strconv.Itoa(i + 1)
			lbl := fmt.Sprintf("%s%s%s (%s: %.2f)", colorBold, exp.Name, colorReset, c.T("weight"), exp.Weight)
			opts = append(opts, menuOption{Key: key, Label: lbl})
		}

		opts = append(opts, menuOption{Key: "-", Label: c.T("clear_all") + " " + c.T("experts")})

		key, ok := c.showMenu(proj, opts, c.T("main_menu"), c.T("additional_parameters"), c.T("experts"))
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}
		if key == "0" {
			return proj
		}

		if key == "+" {
			c.printMenuPath(proj, c.T("main_menu"), c.T("additional_parameters"), c.T("experts"), c.T("add")+" "+c.T("expert"))
			defaultExpertName := fmt.Sprintf("%s %d", c.T("expert"), len(proj.Experts)+1)
			expertName, ok := c.readNameWithDefault(defaultExpertName)
			if !ok {
				continue
			}

			weightPrompt := fmt.Sprintf("  %s (0.00 - 1.00, %s): ", c.T("enter_weight"), c.T("press_enter_to_cancel"))
			w, ok := c.readWeightInput(weightPrompt)
			if !ok {
				continue
			}

			p, errAdd := c.ctrl.AddExpert(ctx, proj.ID, expertName, w)
			if errAdd != nil {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, errAdd)
			} else {
				proj = p
				fmt.Println("  " + colorGreen + c.T("expert") + " " + c.T("added_success") + colorReset)
			}

		} else if key == "-" {
			if c.confirmDeleteInContext(proj, c.T("clear_all")+" "+c.T("experts"), "", c.T("main_menu"), c.T("additional_parameters"), c.T("experts"), c.T("clear_all")+" "+c.T("experts")) {
				p, errClear := c.ctrl.ClearExperts(ctx, proj.ID)
				if errClear != nil {
					fmt.Printf("  "+colorRed+"%v\n"+colorReset, errClear)
				} else {
					proj = p
					fmt.Println("  " + colorGreen + c.T("experts") + " " + c.T("reset_success") + colorReset)
				}
			}

		} else {
			choice, err := strconv.Atoi(key)
			if err != nil || choice-1 < 0 || choice-1 >= len(proj.Experts) {
				continue
			}
			exp := proj.Experts[choice-1]
			proj = c.editSingleExpertFlow(ctx, proj, exp)
		}
	}
	return proj
}

func (c *CLI) editSingleExpertFlow(ctx context.Context, proj *controller.ProjectView, exp controller.ExpertView) *controller.ProjectView {
	for !c.closed {
		for _, e := range proj.Experts {
			if e.ID == exp.ID {
				exp = e
				break
			}
		}

		c.printMenuPath(proj, c.T("main_menu"), c.T("additional_parameters"), c.T("experts"), c.T("edit")+" "+c.T("expert"))
		fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+" ("+colorBold+"%.2f"+colorReset+")\n", c.T("current"), exp.Name, exp.Weight)
		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T("expert"), c.T("name"))},
			{Key: "2", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T("expert"), c.T("weight"))},
			{Key: "-", Label: fmt.Sprintf("%s %s", c.T("delete"), c.T("expert"))},
		}
		choice, ok := c.showMenu(proj, opts)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			newName, ok := c.promptForNewName(
				proj,
				exp.Name,
				"enter_new_expert_name",
				c.T("main_menu"),
				c.T("additional_parameters"),
				c.T("experts"),
				c.T("edit")+" "+c.T("expert")+" "+c.T("name"),
			)
			if !ok {
				continue
			}
			p, err := c.ctrl.EditExpert(ctx, proj.ID, exp.ID, newName, exp.Weight)
			if err == nil {
				proj = p
				fmt.Println("  " + colorGreen + c.T("expert") + " " + c.T("updated_success") + colorReset)
			} else {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "2":
			newWeight, ok := c.promptForNewWeight(
				proj,
				exp.Weight,
				c.T("main_menu"),
				c.T("additional_parameters"),
				c.T("experts"),
				c.T("edit")+" "+c.T("expert")+" "+c.T("weight"),
			)
			if !ok {
				continue
			}
			p, err := c.ctrl.EditExpert(ctx, proj.ID, exp.ID, exp.Name, newWeight)
			if err == nil {
				proj = p
				fmt.Println("  " + colorGreen + c.T("expert") + " " + c.T("updated_success") + colorReset)
			} else {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "-":
			if c.confirmDeleteInContext(proj, exp.Name, "", c.T("main_menu"), c.T("additional_parameters"), c.T("experts"), c.T("delete")+" "+c.T("expert")) {
				p, err := c.ctrl.RemoveExpert(ctx, proj.ID, exp.ID)
				if err == nil {
					return p
				}
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "0":
			return proj
		}
	}
	return proj
}

type namedEntitySpec[T any] struct {
	sections       []string
	singularKey    string
	pluralKey      string
	editPromptKey  string
	clearResultKey string
	deleteWarning  string
	checkDuplicate bool
	items          func(*controller.ProjectView) []T
	getID          func(T) string
	getName        func(T) string
	add            func(context.Context, string, string) (*controller.ProjectView, error)
	edit           func(context.Context, string, string, string) (*controller.ProjectView, error)
	remove         func(context.Context, string, string) (*controller.ProjectView, error)
	clear          func(context.Context, string) (*controller.ProjectView, error)
}

func manageNamedEntitiesFlow[T any](c *CLI, ctx context.Context, proj *controller.ProjectView, spec namedEntitySpec[T]) *controller.ProjectView {
	for !c.closed {
		items := spec.items(proj)
		opts := make([]menuOption, 0, len(items)+3)
		opts = append(opts, menuOption{Key: "+", Label: c.T("add") + " " + c.T(spec.singularKey)})
		for i, item := range items {
			opts = append(opts, menuOption{
				Key:   strconv.Itoa(i + 1),
				Label: fmt.Sprintf("%s%s%s", colorBold, spec.getName(item), colorReset),
			})
		}
		opts = append(opts, menuOption{Key: "-", Label: c.T("clear_all") + " " + c.T(spec.pluralKey)})

		key, ok := c.showMenu(proj, opts, spec.sections...)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}
		if key == "0" {
			return proj
		}

		if key == "+" {
			addSections := appendSection(spec.sections, c.T("add")+" "+c.T(spec.singularKey))
			c.printMenuPath(proj, addSections...)
			var entityName string
			for {
				defaultName := fmt.Sprintf("%s %d", c.T(spec.singularKey), len(items)+1)
				name, okName := c.readNameWithDefault(defaultName)
				if !okName {
					break
				}
				if spec.checkDuplicate && hasDuplicateName(items, name, "", spec.getName, nil) {
					fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T(spec.singularKey), name, c.T("already_exists"))
					continue
				}
				entityName = name
				break
			}
			if entityName == "" {
				continue
			}
			p, errAdd := spec.add(ctx, proj.ID, entityName)
			if errAdd != nil {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, errAdd)
			} else {
				proj = p
				fmt.Println("  " + colorGreen + c.T(spec.singularKey) + " " + c.T("added_success") + colorReset)
			}
		} else if key == "-" {
			clearTitle := c.T("clear_all") + " " + c.T(spec.pluralKey)
			clearSections := appendSection(spec.sections, clearTitle)
			if c.confirmDeleteInContext(proj, clearTitle, "", clearSections...) {
				p, errClear := spec.clear(ctx, proj.ID)
				if errClear != nil {
					fmt.Printf("  "+colorRed+"%v\n"+colorReset, errClear)
				} else {
					proj = p
					fmt.Println("  " + colorGreen + c.T(spec.pluralKey) + " " + c.T(spec.clearResultKey) + colorReset)
				}
			}
		} else {
			choice, err := strconv.Atoi(key)
			if err != nil || choice-1 < 0 || choice-1 >= len(items) {
				continue
			}
			proj = editNamedEntityFlow(c, ctx, proj, items[choice-1], spec)
		}
	}
	return proj
}

func editNamedEntityFlow[T any](c *CLI, ctx context.Context, proj *controller.ProjectView, item T, spec namedEntitySpec[T]) *controller.ProjectView {
	itemID := spec.getID(item)
	for !c.closed {
		items := spec.items(proj)
		for _, cur := range items {
			if spec.getID(cur) == itemID {
				item = cur
				break
			}
		}

		editTitle := c.T("edit") + " " + c.T(spec.singularKey)
		editSections := appendSection(spec.sections, editTitle)
		c.printMenuPath(proj, editSections...)
		fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+"\n", c.T("current"), spec.getName(item))
		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T(spec.singularKey), c.T("name"))},
			{Key: "-", Label: fmt.Sprintf("%s %s", c.T("delete"), c.T(spec.singularKey))},
		}
		choice, ok := c.showMenu(proj, opts)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			renameSections := appendSection(spec.sections, editTitle+" "+c.T("name"))
			newName, ok := c.promptForNewName(proj, spec.getName(item), spec.editPromptKey, renameSections...)
			if !ok {
				continue
			}
			if spec.checkDuplicate && hasDuplicateName(items, newName, itemID, spec.getName, spec.getID) {
				fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T(spec.singularKey), newName, c.T("already_exists"))
				continue
			}
			p, err := spec.edit(ctx, proj.ID, itemID, newName)
			if err == nil {
				proj = p
				fmt.Println("  " + colorGreen + c.T(spec.singularKey) + " " + c.T("updated_success") + colorReset)
			} else {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "-":
			delSections := appendSection(spec.sections, c.T("delete")+" "+c.T(spec.singularKey))
			if c.confirmDeleteInContext(proj, spec.getName(item), spec.deleteWarning, delSections...) {
				p, err := spec.remove(ctx, proj.ID, itemID)
				if err == nil {
					return p
				}
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "0":
			return proj
		}
	}
	return proj
}

func (c *CLI) manageIntrusionModesAndEffectsFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	for !c.closed {
		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s (%d)", c.T("intrusion_modes"), len(proj.IntrusionModes))},
			{Key: "2", Label: fmt.Sprintf("%s (%d)", c.T("effects"), len(proj.Effects))},
			{Key: "3", Label: fmt.Sprintf("%s (%d)", c.T("intrusion_effect_mappings"), len(proj.IntrusionEffectMappings))},
		}
		choice, ok := c.showMenu(proj, opts, c.T("main_menu"), c.T("intrusion_modes_and_effects"))
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			proj = manageScoredEntitiesFlow(c, ctx, proj, scoredEntitySpec[controller.IntrusionModeView]{
				pluralKey:      "intrusion_modes",
				singularKey:    "intrusion_mode",
				metricKey:      "probability",
				scorePromptKey: "enter_probability",
				rowTypeKey:     "attacker",
				editPromptKey:  "enter_new_intrusion_mode_name",
				items:          func(p *controller.ProjectView) []controller.IntrusionModeView { return p.IntrusionModes },
				rows: func(p *controller.ProjectView) []scoreRow {
					return toScoreRows(p.Attackers, func(a controller.AttackerView) scoreRow {
						return scoreRow{ID: a.ID, Name: a.Name}
					})
				},
				getID:   func(item controller.IntrusionModeView) string { return item.ID },
				getName: func(item controller.IntrusionModeView) string { return item.Name },
				getScoresMap: func(item controller.IntrusionModeView) map[string]map[string]float64 {
					return item.Probabilities
				},
				add: func(ctx context.Context, projID, name string, scores map[string]map[string]float64) (*controller.ProjectView, error) {
					return c.ctrl.AddIntrusionMode(ctx, projID, controller.IntrusionModeView{Name: name, Probabilities: scores})
				},
				updateName: func(ctx context.Context, projID string, item controller.IntrusionModeView, name string) (*controller.ProjectView, error) {
					item.Name = name
					return c.ctrl.UpdateIntrusionMode(ctx, projID, item)
				},
				updateScores: func(ctx context.Context, projID string, item controller.IntrusionModeView, scores map[string]map[string]float64) (*controller.ProjectView, error) {
					item.Probabilities = scores
					return c.ctrl.UpdateIntrusionMode(ctx, projID, item)
				},
				remove: c.ctrl.RemoveIntrusionMode,
				clear:  c.ctrl.ClearIntrusionModes,
			})
		case "2":
			proj = manageScoredEntitiesFlow(c, ctx, proj, scoredEntitySpec[controller.EffectView]{
				pluralKey:      "effects",
				singularKey:    "effect",
				metricKey:      "severity",
				scorePromptKey: "enter_severity",
				rowTypeKey:     "target",
				editPromptKey:  "enter_new_effect_name",
				items:          func(p *controller.ProjectView) []controller.EffectView { return p.Effects },
				rows: func(p *controller.ProjectView) []scoreRow {
					return toScoreRows(p.Targets, func(t controller.TargetView) scoreRow {
						return scoreRow{ID: t.ID, Name: t.Name}
					})
				},
				getID:   func(item controller.EffectView) string { return item.ID },
				getName: func(item controller.EffectView) string { return item.Name },
				getScoresMap: func(item controller.EffectView) map[string]map[string]float64 {
					return item.Severities
				},
				add: func(ctx context.Context, projID, name string, scores map[string]map[string]float64) (*controller.ProjectView, error) {
					return c.ctrl.AddEffect(ctx, projID, controller.EffectView{Name: name, Severities: scores})
				},
				updateName: func(ctx context.Context, projID string, item controller.EffectView, name string) (*controller.ProjectView, error) {
					item.Name = name
					return c.ctrl.UpdateEffect(ctx, projID, item)
				},
				updateScores: func(ctx context.Context, projID string, item controller.EffectView, scores map[string]map[string]float64) (*controller.ProjectView, error) {
					item.Severities = scores
					return c.ctrl.UpdateEffect(ctx, projID, item)
				},
				remove: c.ctrl.RemoveEffect,
				clear:  c.ctrl.ClearEffects,
			})
		case "3":
			proj = c.manageMappingsSubmenu(ctx, proj)
		case "0":
			return proj
		}
	}
	return proj
}

func (c *CLI) manageAdditionalParametersFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	for !c.closed {
		opts := []menuOption{
			{Key: "1", Label: c.T("edit") + " " + c.T("project_name")},
			{Key: "2", Label: fmt.Sprintf("%s (%d)", c.T("experts"), len(proj.Experts))},
			{Key: "3", Label: fmt.Sprintf("%s (%d)", c.T("attackers"), len(proj.Attackers))},
			{Key: "4", Label: fmt.Sprintf("%s (%d)", c.T("targets"), len(proj.Targets))},
			{Key: "5", Label: c.T("max_scale")},
			{Key: "6", Label: c.T("matrix_size")},
		}
		choice, ok := c.showMenu(proj, opts, c.T("main_menu"), c.T("additional_parameters"))
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			proj = c.editProjectNameFlow(ctx, proj)
		case "2":
			proj = c.manageExpertsFlow(ctx, proj)
		case "3":
			proj = manageNamedEntitiesFlow(c, ctx, proj, namedEntitySpec[controller.AttackerView]{
				sections:       []string{c.T("main_menu"), c.T("additional_parameters"), c.T("attackers")},
				singularKey:    "attacker",
				pluralKey:      "attackers",
				editPromptKey:  "enter_new_attacker_name",
				clearResultKey: "reset_success",
				items:          func(p *controller.ProjectView) []controller.AttackerView { return p.Attackers },
				getID:          func(a controller.AttackerView) string { return a.ID },
				getName:        func(a controller.AttackerView) string { return a.Name },
				add:            c.ctrl.AddAttacker,
				edit:           c.ctrl.EditAttacker,
				remove:         c.ctrl.RemoveAttacker,
				clear:          c.ctrl.ClearAttackers,
			})
		case "4":
			proj = manageNamedEntitiesFlow(c, ctx, proj, namedEntitySpec[controller.TargetView]{
				sections:       []string{c.T("main_menu"), c.T("additional_parameters"), c.T("targets")},
				singularKey:    "target",
				pluralKey:      "targets",
				editPromptKey:  "enter_new_target_name",
				clearResultKey: "reset_success",
				items:          func(p *controller.ProjectView) []controller.TargetView { return p.Targets },
				getID:          func(t controller.TargetView) string { return t.ID },
				getName:        func(t controller.TargetView) string { return t.Name },
				add:            c.ctrl.AddTarget,
				edit:           c.ctrl.EditTarget,
				remove:         c.ctrl.RemoveTarget,
				clear:          c.ctrl.ClearTargets,
			})
		case "5":
			proj = c.setMaxScaleFlow(ctx, proj)
		case "6":
			proj = c.setMatrixSizeFlow(ctx, proj)
		case "0":
			return proj
		}
	}
	return proj
}

type scoredEntitySpec[T any] struct {
	pluralKey      string
	singularKey    string
	metricKey      string
	scorePromptKey string
	rowTypeKey     string
	editPromptKey  string
	items          func(*controller.ProjectView) []T
	rows           func(*controller.ProjectView) []scoreRow
	getID          func(T) string
	getName        func(T) string
	getScoresMap   func(T) map[string]map[string]float64
	add            func(context.Context, string, string, map[string]map[string]float64) (*controller.ProjectView, error)
	updateName     func(context.Context, string, T, string) (*controller.ProjectView, error)
	updateScores   func(context.Context, string, T, map[string]map[string]float64) (*controller.ProjectView, error)
	remove         func(context.Context, string, string) (*controller.ProjectView, error)
	clear          func(context.Context, string) (*controller.ProjectView, error)
}

func manageScoredEntitiesFlow[T any](c *CLI, ctx context.Context, proj *controller.ProjectView, spec scoredEntitySpec[T]) *controller.ProjectView {
	sections := []string{c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T(spec.pluralKey)}
	for !c.closed {
		items := spec.items(proj)
		opts := make([]menuOption, 0, len(items)+3)
		opts = append(opts, menuOption{Key: "+", Label: c.T("add") + " " + c.T(spec.singularKey)})
		for i, item := range items {
			opts = append(opts, menuOption{
				Key:   strconv.Itoa(i + 1),
				Label: fmt.Sprintf("%s%s%s", colorBold, spec.getName(item), colorReset),
			})
		}
		opts = append(opts, menuOption{Key: "-", Label: c.T("clear_all") + " " + c.T(spec.pluralKey)})

		key, ok := c.showMenu(proj, opts, sections...)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}
		if key == "0" {
			return proj
		}

		if key == "+" {
			proj = addScoredEntityFlow(c, ctx, proj, spec)
		} else if key == "-" {
			clearTitle := c.T("clear_all") + " " + c.T(spec.pluralKey)
			if c.confirmDeleteInContext(proj, clearTitle, "", appendSection(sections, clearTitle)...) {
				p, errClear := spec.clear(ctx, proj.ID)
				if errClear != nil {
					fmt.Printf("  "+colorRed+"%v\n"+colorReset, errClear)
				} else {
					proj = p
					fmt.Println("  " + colorGreen + c.T(spec.pluralKey) + " " + c.T("cleared_success") + colorReset)
				}
			}
		} else {
			choice, err := strconv.Atoi(key)
			if err != nil || choice-1 < 0 || choice-1 >= len(items) {
				continue
			}
			proj = editScoredEntityFlow(c, ctx, proj, items[choice-1], spec)
		}
	}
	return proj
}

func addScoredEntityFlow[T any](c *CLI, ctx context.Context, proj *controller.ProjectView, spec scoredEntitySpec[T]) *controller.ProjectView {
	c.printMenuPath(proj, c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T(spec.pluralKey), c.T("add")+" "+c.T(spec.singularKey))
	items := spec.items(proj)
	var entityName string
	for {
		defaultName := fmt.Sprintf("%s %d", c.T(spec.singularKey), len(items)+1)
		name, ok := c.readNameWithDefault(defaultName)
		if !ok {
			return proj
		}
		if hasDuplicateName(items, name, "", spec.getName, nil) {
			fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T(spec.singularKey), name, c.T("already_exists"))
			continue
		}
		entityName = name
		break
	}

	scores, ok := c.promptNewScores(spec.scorePromptKey, entityName, c.T(spec.rowTypeKey), spec.rows(proj), proj.Experts, proj.MaxScale)
	if !ok {
		return proj
	}

	p, err := spec.add(ctx, proj.ID, entityName, scores)
	if err != nil {
		fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
		return proj
	}
	fmt.Println("  " + colorGreen + c.T(spec.singularKey) + " " + c.T("added_success") + colorReset)
	return p
}

func editScoredEntityFlow[T any](c *CLI, ctx context.Context, proj *controller.ProjectView, item T, spec scoredEntitySpec[T]) *controller.ProjectView {
	itemID := spec.getID(item)
	for !c.closed {
		items := spec.items(proj)
		for _, cur := range items {
			if spec.getID(cur) == itemID {
				item = cur
				break
			}
		}

		c.printMenuPath(proj, c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T(spec.pluralKey), c.T("edit")+" "+c.T(spec.singularKey))
		fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+"\n", c.T("current"), spec.getName(item))
		rows := spec.rows(proj)
		c.printScoreMatrix(c.T(spec.metricKey), rows, proj.Experts, scoreLookup(spec.getScoresMap(item)))

		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T(spec.singularKey), c.T("name"))},
			{Key: "2", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T(spec.metricKey), c.T("scores"))},
			{Key: "-", Label: fmt.Sprintf("%s %s", c.T("delete"), c.T(spec.singularKey))},
		}
		choice, ok := c.showMenu(proj, opts)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			newName, ok := c.promptForNewName(
				proj,
				spec.getName(item),
				spec.editPromptKey,
				c.T("main_menu"),
				c.T("intrusion_modes_and_effects"),
				c.T(spec.pluralKey),
				c.T("edit")+" "+c.T(spec.singularKey)+" "+c.T("name"),
			)
			if !ok {
				continue
			}
			if hasDuplicateName(items, newName, itemID, spec.getName, spec.getID) {
				fmt.Printf("  "+colorRed+"%s '%s' %s\n"+colorReset, c.T(spec.singularKey), newName, c.T("already_exists"))
				continue
			}
			p, err := spec.updateName(ctx, proj.ID, item, newName)
			if err == nil {
				proj = p
				fmt.Println("  " + colorGreen + c.T(spec.singularKey) + " " + c.T("updated_success") + colorReset)
			} else {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "2":
			scores, ok := c.promptEditScores(c.T(spec.metricKey), spec.getName(item), c.T(spec.rowTypeKey), rows, proj.Experts, spec.getScoresMap(item), proj.MaxScale)
			if !ok {
				return proj
			}
			p, err := spec.updateScores(ctx, proj.ID, item, scores)
			if err == nil {
				proj = p
				fmt.Println("  " + colorGreen + c.T(spec.singularKey) + " " + c.T("updated_success") + colorReset)
			} else {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "-":
			if c.confirmDeleteInContext(proj, spec.getName(item), c.T("linked_mappings_deleted_warning"), c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T(spec.pluralKey), c.T("delete")+" "+c.T(spec.singularKey)) {
				p, err := spec.remove(ctx, proj.ID, itemID)
				if err == nil {
					return p
				}
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
			}
		case "0":
			return proj
		}
	}
	return proj
}

func (c *CLI) manageMappingsSubmenu(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	sections := []string{c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T("intrusion_effect_mappings")}
	for !c.closed {
		opts := make([]menuOption, 0, len(proj.IntrusionEffectMappings)+3)
		opts = append(opts, menuOption{Key: "+", Label: c.T("create") + " " + c.T("mapping")})
		for i, mp := range proj.IntrusionEffectMappings {
			opts = append(opts, menuOption{
				Key:   strconv.Itoa(i + 1),
				Label: fmt.Sprintf("%s%s%s -> %s%s%s", colorBold, mp.IntrusionModeName, colorReset, colorBold, mp.EffectName, colorReset),
			})
		}
		opts = append(opts, menuOption{Key: "-", Label: c.T("clear_all") + " " + c.T("intrusion_effect_mappings")})

		choiceStr, ok := c.showMenu(proj, opts, sections...)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}
		if choiceStr == "0" {
			return proj
		}

		if choiceStr == "+" {
			if len(proj.IntrusionModes) == 0 {
				c.showNoticeAndAwait("intrusion_modes_required")
				continue
			}
			if len(proj.Effects) == 0 {
				c.showNoticeAndAwait("effects_required")
				continue
			}

			modeItems := formatUsageItems(
				proj.IntrusionModes,
				proj.IntrusionEffectMappings,
				func(m controller.IntrusionModeView) string { return m.ID },
				func(m controller.IntrusionModeView) string { return m.Name },
				func(mp controller.IntrusionEffectMappingView) string { return mp.IntrusionModeID },
			)
			effectItems := formatUsageItems(
				proj.Effects,
				proj.IntrusionEffectMappings,
				func(ef controller.EffectView) string { return ef.ID },
				func(ef controller.EffectView) string { return ef.Name },
				func(mp controller.IntrusionEffectMappingView) string { return mp.EffectID },
			)

			proj = c.runMappingPairSelector(
				proj,
				"intrusion_modes", "intrusion_mode",
				"effects", "effect",
				modeItems, effectItems,
				func(idx int) string { return proj.IntrusionModes[idx].Name },
				[]string{c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T("intrusion_effect_mappings"), c.T("create") + " " + c.T("mapping")},
				func(idx1, idx2 int) (bool, *controller.ProjectView) {
					selMode := proj.IntrusionModes[idx1]
					selEffect := proj.Effects[idx2]
					if hasMappingPair(proj.IntrusionEffectMappings, selMode.ID, selEffect.ID, func(m controller.IntrusionEffectMappingView) (string, string) { return m.IntrusionModeID, m.EffectID }) {
						fmt.Printf("  "+colorRed+"%s '%s' -> '%s' %s\n"+colorReset, c.T("mapping"), selMode.Name, selEffect.Name, c.T("already_exists"))
						return false, proj
					}
					p, errMap := c.ctrl.AddMapping(ctx, proj.ID, selMode.ID, selEffect.ID)
					if errMap != nil {
						fmt.Printf("  "+colorRed+"%v\n"+colorReset, errMap)
						return true, proj
					}
					fmt.Printf("  "+colorGreen+"%s '%s' -> '%s' %s\n"+colorReset, c.T("mapping"), selMode.Name, selEffect.Name, c.T("added_success"))
					return true, p
				},
			)
			if c.closed {
				return proj
			}

		} else if choiceStr == "-" {
			if c.confirmDeleteInContext(proj, c.T("clear_all")+" "+c.T("intrusion_effect_mappings"), "", c.T("main_menu"), c.T("intrusion_modes_and_effects"), c.T("intrusion_effect_mappings"), c.T("clear_all")+" "+c.T("intrusion_effect_mappings")) {
				p, errClear := c.ctrl.ClearMappings(ctx, proj.ID)
				if errClear != nil {
					fmt.Printf("  "+colorRed+"%v\n"+colorReset, errClear)
				} else {
					proj = p
					fmt.Println("  " + colorGreen + c.T("intrusion_effect_mappings") + " " + c.T("cleared_success") + colorReset)
				}
			}

		} else {
			choice, errParse := strconv.Atoi(choiceStr)
			if errParse != nil || choice < 1 || choice > len(proj.IntrusionEffectMappings) {
				continue
			}
			mp := proj.IntrusionEffectMappings[choice-1]
			mapLabel := fmt.Sprintf("%s -> %s", mp.IntrusionModeName, mp.EffectName)
			viewSections := appendSection(sections, mapLabel)
			for !c.closed {
				c.printMenuPath(proj, viewSections...)
				fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+"\n", c.T("current"), mapLabel)
				actChoice, okAct := c.showMenu(proj, []menuOption{{Key: "-", Label: c.T("delete") + " " + c.T("mapping")}})
				if !okAct {
					if c.closed {
						return proj
					}
					continue
				}
				if actChoice == "0" {
					break
				}
				if actChoice == "-" {
					delSections := appendSection(sections, c.T("delete")+" "+c.T("mapping"))
					if c.confirmDeleteInContext(proj, mapLabel, "", delSections...) {
						p, errDel := c.ctrl.RemoveMapping(ctx, proj.ID, mp.ID)
						if errDel == nil {
							proj = p
							break
						}
						fmt.Printf("  "+colorRed+"%v\n"+colorReset, errDel)
					}
				}
			}
		}
	}
	return proj
}

func (c *CLI) setMaxScaleFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	c.printMenuPath(proj, c.T("main_menu"), c.T("additional_parameters"), c.T("max_scale"))
	fmt.Printf("  "+colorRed+colorBold+"[!] %s"+colorReset+"\n\n", c.T("scale_change_warning"))
	for {
		fmt.Printf("  %s (%s: %.0f) %s: ", c.T("enter_score"), c.T("current"), proj.MaxScale, c.T("press_enter_to_cancel"))
		valStr := c.readString()
		if valStr == "" {
			c.printCancelled()
			return proj
		}
		val, err := parseWeightInput(valStr)
		if err != nil || val <= 0 {
			fmt.Println("  " + colorRed + c.T("invalid_selection") + colorReset)
			continue
		}
		if val == proj.MaxScale {
			return proj
		}
		p, errSet := c.ctrl.SetMaxScale(ctx, proj.ID, val)
		if errSet != nil {
			fmt.Printf("  "+colorRed+"%v\n"+colorReset, errSet)
			return proj
		}
		fmt.Println("  " + colorGreen + c.T("max_scale") + " " + c.T("updated_success") + colorReset)
		return p
	}
}

func (c *CLI) setMatrixSizeFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	c.printMenuPath(proj, c.T("main_menu"), c.T("additional_parameters"), c.T("matrix_size"))
	for {
		fmt.Printf("  %s (%s: %d) %s: ", c.T("enter_matrix_size"), c.T("current"), proj.MatrixSize, c.T("press_enter_to_cancel"))
		valStr := c.readString()
		if valStr == "" {
			c.printCancelled()
			return proj
		}
		val, err := strconv.Atoi(valStr)
		if err != nil || val < 2 {
			fmt.Println("  " + colorRed + c.T("invalid_selection") + colorReset)
			continue
		}
		p, errSet := c.ctrl.SetMatrixSize(ctx, proj.ID, val)
		if errSet != nil {
			fmt.Printf("  "+colorRed+"%v\n"+colorReset, errSet)
			return proj
		}
		fmt.Println("  " + colorGreen + c.T("matrix_size") + " " + c.T("updated_success") + colorReset)
		return p
	}
}

func (c *CLI) manageCountermeasuresFlow(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	for !c.closed {
		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s (%d)", c.T("countermeasure_catalog"), len(proj.Countermeasures))},
			{Key: "2", Label: fmt.Sprintf("%s (%d)", c.T("intrusion_mode_mappings"), len(proj.CountermeasureIntrusionMappings))},
			{Key: "3", Label: fmt.Sprintf("%s (%d)", c.T("effect_mappings"), len(proj.CountermeasureEffectMappings))},
		}
		choice, ok := c.showMenu(proj, opts, c.T("main_menu"), c.T("countermeasures"))
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}

		switch choice {
		case "1":
			proj = manageNamedEntitiesFlow(c, ctx, proj, namedEntitySpec[controller.CountermeasureView]{
				sections:       []string{c.T("main_menu"), c.T("countermeasures"), c.T("countermeasure_catalog")},
				singularKey:    "countermeasure",
				pluralKey:      "countermeasures",
				editPromptKey:  "enter_new_countermeasure_name",
				clearResultKey: "cleared_success",
				deleteWarning:  c.T("linked_mappings_deleted_warning"),
				checkDuplicate: true,
				items:          func(p *controller.ProjectView) []controller.CountermeasureView { return p.Countermeasures },
				getID:          func(item controller.CountermeasureView) string { return item.ID },
				getName:        func(item controller.CountermeasureView) string { return item.Name },
				add:            c.ctrl.AddCountermeasure,
				edit:           c.ctrl.EditCountermeasure,
				remove:         c.ctrl.RemoveCountermeasure,
				clear:          c.ctrl.ClearCountermeasures,
			})
		case "2":
			proj = c.manageCountermeasureIntrusionMappingsSubmenu(ctx, proj)
		case "3":
			proj = c.manageCountermeasureEffectMappingsSubmenu(ctx, proj)
		case "0":
			return proj
		}
	}
	return proj
}

func formatUsageItems[T any, M any](
	items []T,
	mappings []M,
	itemID func(T) string,
	itemName func(T) string,
	mapItemID func(M) string,
) []string {
	usage := make(map[string]int, len(items))
	for _, mp := range mappings {
		usage[mapItemID(mp)]++
	}
	res := make([]string, len(items))
	for i, item := range items {
		cnt := usage[itemID(item)]
		name := itemName(item)
		if cnt == 0 {
			name = colorBold + name + colorReset
		}
		res[i] = fmt.Sprintf("%s (%d)", name, cnt)
	}
	return res
}

func (c *CLI) runMappingPairSelector(
	proj *controller.ProjectView,
	step1TitleKey string,
	step1PromptKey string,
	step2TitleKey string,
	step2PromptKey string,
	step1Items []string,
	step2Items []string,
	step1Name func(int) string,
	sections []string,
	onPair func(idx1, idx2 int) (done bool, nextProj *controller.ProjectView),
) *controller.ProjectView {
	for !c.closed {
		idx1, ok1 := c.selectFromList(proj, c.T(step1TitleKey)+":", c.T(step1PromptKey), step1Items, sections...)
		if !ok1 {
			if c.closed {
				return proj
			}
			continue
		}
		if idx1 == 0 {
			break
		}
		fmt.Println()

		prompt2 := fmt.Sprintf("%s %s '%s%s%s'", c.T(step2PromptKey), c.T("for"), colorBold, step1Name(idx1-1), colorReset)
		idx2, ok2 := c.selectFromList(proj, c.T(step2TitleKey)+":", prompt2, step2Items, sections...)
		if !ok2 {
			if c.closed {
				return proj
			}
			continue
		}
		if idx2 == 0 {
			continue
		}

		done, nextProj := onPair(idx1-1, idx2-1)
		proj = nextProj
		if done || c.closed {
			break
		}
	}
	return proj
}

type cmMappingSpec[T any, M any] struct {
	listKey           string
	targetPluralKey   string
	targetSingularKey string
	targetRequiredKey string
	metricKey         string
	scorePromptKey    string
	rowTypeKey        string
	targets           func(*controller.ProjectView) []T
	targetID          func(T) string
	targetName        func(T) string
	mappings          func(*controller.ProjectView) []M
	mappingID         func(M) string
	mappingPairIDs    func(M) (cmID, targetID string)
	mappingPairNames  func(M) (cmName, targetName string)
	rows              func(*controller.ProjectView) []scoreRow
	getScoresMap      func(M) map[string]map[string]float64
	add               func(context.Context, string, string, string, map[string]map[string]float64) (*controller.ProjectView, error)
	update            func(context.Context, string, string, map[string]map[string]float64) (*controller.ProjectView, error)
	remove            func(context.Context, string, string) (*controller.ProjectView, error)
	clear             func(context.Context, string) (*controller.ProjectView, error)
}

func manageCountermeasureMappingsFlow[T any, M any](c *CLI, ctx context.Context, proj *controller.ProjectView, spec cmMappingSpec[T, M]) *controller.ProjectView {
	sections := []string{c.T("main_menu"), c.T("countermeasures"), c.T(spec.listKey)}
	for !c.closed {
		mappings := spec.mappings(proj)
		opts := make([]menuOption, 0, len(mappings)+3)
		opts = append(opts, menuOption{Key: "+", Label: c.T("create") + " " + c.T("mapping")})
		for i, mp := range mappings {
			cmName, tgtName := spec.mappingPairNames(mp)
			opts = append(opts, menuOption{
				Key:   strconv.Itoa(i + 1),
				Label: fmt.Sprintf("%s%s%s -> %s%s%s", colorBold, cmName, colorReset, colorBold, tgtName, colorReset),
			})
		}
		opts = append(opts, menuOption{Key: "-", Label: c.T("clear_all") + " " + c.T(spec.listKey)})

		key, ok := c.showMenu(proj, opts, sections...)
		if !ok {
			if c.closed {
				return proj
			}
			continue
		}
		if key == "0" {
			return proj
		}

		if key == "+" {
			if len(proj.Countermeasures) == 0 {
				c.showNoticeAndAwait("countermeasures_required")
				continue
			}
			targets := spec.targets(proj)
			if len(targets) == 0 {
				c.showNoticeAndAwait(spec.targetRequiredKey)
				continue
			}
			targetItems := formatUsageItems(targets, mappings, spec.targetID, spec.targetName, func(m M) string {
				_, tgtID := spec.mappingPairIDs(m)
				return tgtID
			})
			cmItems := formatUsageItems(proj.Countermeasures, mappings, func(cm controller.CountermeasureView) string { return cm.ID }, func(cm controller.CountermeasureView) string { return cm.Name }, func(m M) string {
				cmID, _ := spec.mappingPairIDs(m)
				return cmID
			})
			createSections := appendSection(sections, c.T("create")+" "+c.T("mapping"))
			proj = c.runMappingPairSelector(
				proj,
				spec.targetPluralKey, spec.targetSingularKey,
				"countermeasures", "countermeasure",
				targetItems, cmItems,
				func(idx int) string { return spec.targetName(targets[idx]) },
				createSections,
				func(tgtIdx, cmIdx int) (bool, *controller.ProjectView) {
					selTgt := targets[tgtIdx]
					selCM := proj.Countermeasures[cmIdx]
					tgtID := spec.targetID(selTgt)
					tgtName := spec.targetName(selTgt)
					if hasMappingPair(mappings, selCM.ID, tgtID, spec.mappingPairIDs) {
						fmt.Printf("  "+colorRed+"%s '%s' -> '%s' %s\n"+colorReset, c.T("mapping"), selCM.Name, tgtName, c.T("already_exists"))
						return false, proj
					}
					mapLabel := fmt.Sprintf("%s -> %s", selCM.Name, tgtName)
					scores, okScores := c.promptNewScores(spec.scorePromptKey, mapLabel, c.T(spec.rowTypeKey), spec.rows(proj), proj.Experts, proj.MaxScale)
					if !okScores {
						return true, proj
					}
					p, errMap := spec.add(ctx, proj.ID, selCM.ID, tgtID, scores)
					if errMap != nil {
						fmt.Printf("  "+colorRed+"%v\n"+colorReset, errMap)
						return true, proj
					}
					fmt.Printf("  "+colorGreen+"%s '%s' -> '%s' %s\n"+colorReset, c.T("mapping"), selCM.Name, tgtName, c.T("added_success"))
					return true, p
				},
			)
			if c.closed {
				return proj
			}
		} else if key == "-" {
			clearTitle := c.T("clear_all") + " " + c.T(spec.listKey)
			clearSections := appendSection(sections, clearTitle)
			if c.confirmDeleteInContext(proj, clearTitle, "", clearSections...) {
				p, errClear := spec.clear(ctx, proj.ID)
				if errClear != nil {
					fmt.Printf("  "+colorRed+"%v\n"+colorReset, errClear)
				} else {
					proj = p
					fmt.Println("  " + colorGreen + c.T(spec.listKey) + " " + c.T("cleared_success") + colorReset)
				}
			}
		} else {
			choice, err := strconv.Atoi(key)
			if err != nil || choice-1 < 0 || choice-1 >= len(mappings) {
				continue
			}
			var exited bool
			proj, exited = editScoredMappingFlow(c, ctx, proj, spec.mappingID(mappings[choice-1]), sections, spec)
			if exited {
				return proj
			}
		}
	}
	return proj
}

func editScoredMappingFlow[T any, M any](c *CLI, ctx context.Context, proj *controller.ProjectView, mapID string, sections []string, spec cmMappingSpec[T, M]) (*controller.ProjectView, bool) {
	for !c.closed {
		var mp M
		found := false
		for _, item := range spec.mappings(proj) {
			if spec.mappingID(item) == mapID {
				mp = item
				found = true
				break
			}
		}
		if !found {
			break
		}

		cmName, tgtName := spec.mappingPairNames(mp)
		mapLabel := fmt.Sprintf("%s -> %s", cmName, tgtName)
		editSections := appendSection(sections, mapLabel)
		c.printMenuPath(proj, editSections...)
		fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+"\n", c.T("current"), mapLabel)
		rows := spec.rows(proj)
		c.printScoreMatrix(c.T(spec.metricKey), rows, proj.Experts, scoreLookup(spec.getScoresMap(mp)))
		opts := []menuOption{
			{Key: "1", Label: fmt.Sprintf("%s %s %s", c.T("edit"), c.T(spec.metricKey), c.T("scores"))},
			{Key: "-", Label: fmt.Sprintf("%s %s", c.T("delete"), c.T("mapping"))},
		}
		actChoice, ok := c.showMenu(proj, opts)
		if !ok {
			if c.closed {
				return proj, true
			}
			continue
		}
		if actChoice == "1" {
			scores, ok := c.promptEditScores(c.T(spec.metricKey), mapLabel, c.T(spec.rowTypeKey), rows, proj.Experts, spec.getScoresMap(mp), proj.MaxScale)
			if !ok {
				return proj, true
			}
			p, errUpdate := spec.update(ctx, proj.ID, mapID, scores)
			if errUpdate != nil {
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, errUpdate)
			} else {
				proj = p
				fmt.Println("  " + colorGreen + c.T("mapping") + " " + c.T("updated_success") + colorReset)
			}
		} else if actChoice == "-" {
			delSections := appendSection(sections, c.T("delete")+" "+c.T("mapping"))
			if c.confirmDeleteInContext(proj, mapLabel, "", delSections...) {
				p, errDel := spec.remove(ctx, proj.ID, mapID)
				if errDel == nil {
					return p, false
				}
				fmt.Printf("  "+colorRed+"%v\n"+colorReset, errDel)
			}
		} else if actChoice == "0" {
			break
		}
	}
	return proj, false
}

func (c *CLI) manageCountermeasureIntrusionMappingsSubmenu(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	return manageCountermeasureMappingsFlow(c, ctx, proj, cmMappingSpec[controller.IntrusionModeView, controller.CountermeasureIntrusionMappingView]{
		listKey:           "intrusion_mode_mappings",
		targetPluralKey:   "intrusion_modes",
		targetSingularKey: "intrusion_mode",
		targetRequiredKey: "intrusion_modes_required",
		metricKey:         "probability",
		scorePromptKey:    "enter_probability",
		rowTypeKey:        "attacker",
		targets:           func(p *controller.ProjectView) []controller.IntrusionModeView { return p.IntrusionModes },
		targetID:          func(m controller.IntrusionModeView) string { return m.ID },
		targetName:        func(m controller.IntrusionModeView) string { return m.Name },
		mappings:          func(p *controller.ProjectView) []controller.CountermeasureIntrusionMappingView { return p.CountermeasureIntrusionMappings },
		mappingID:         func(mp controller.CountermeasureIntrusionMappingView) string { return mp.ID },
		mappingPairIDs:    func(mp controller.CountermeasureIntrusionMappingView) (string, string) { return mp.CountermeasureID, mp.IntrusionModeID },
		mappingPairNames:  func(mp controller.CountermeasureIntrusionMappingView) (string, string) { return mp.CountermeasureName, mp.IntrusionModeName },
		rows: func(p *controller.ProjectView) []scoreRow {
			return toScoreRows(p.Attackers, func(a controller.AttackerView) scoreRow { return scoreRow{ID: a.ID, Name: a.Name} })
		},
		getScoresMap: func(mp controller.CountermeasureIntrusionMappingView) map[string]map[string]float64 { return mp.PostProbabilities },
		add:          c.ctrl.AddCountermeasureIntrusionMapping,
		update:       c.ctrl.UpdateCountermeasureIntrusionMapping,
		remove:       c.ctrl.RemoveCountermeasureIntrusionMapping,
		clear:        c.ctrl.ClearCountermeasureIntrusionMappings,
	})
}

func (c *CLI) manageCountermeasureEffectMappingsSubmenu(ctx context.Context, proj *controller.ProjectView) *controller.ProjectView {
	return manageCountermeasureMappingsFlow(c, ctx, proj, cmMappingSpec[controller.EffectView, controller.CountermeasureEffectMappingView]{
		listKey:           "effect_mappings",
		targetPluralKey:   "effects",
		targetSingularKey: "effect",
		targetRequiredKey: "effects_required",
		metricKey:         "severity",
		scorePromptKey:    "enter_severity",
		rowTypeKey:        "target",
		targets:           func(p *controller.ProjectView) []controller.EffectView { return p.Effects },
		targetID:          func(ef controller.EffectView) string { return ef.ID },
		targetName:        func(ef controller.EffectView) string { return ef.Name },
		mappings:          func(p *controller.ProjectView) []controller.CountermeasureEffectMappingView { return p.CountermeasureEffectMappings },
		mappingID:         func(mp controller.CountermeasureEffectMappingView) string { return mp.ID },
		mappingPairIDs:    func(mp controller.CountermeasureEffectMappingView) (string, string) { return mp.CountermeasureID, mp.EffectID },
		mappingPairNames:  func(mp controller.CountermeasureEffectMappingView) (string, string) { return mp.CountermeasureName, mp.EffectName },
		rows: func(p *controller.ProjectView) []scoreRow {
			return toScoreRows(p.Targets, func(t controller.TargetView) scoreRow { return scoreRow{ID: t.ID, Name: t.Name} })
		},
		getScoresMap: func(mp controller.CountermeasureEffectMappingView) map[string]map[string]float64 { return mp.PostSeverities },
		add:          c.ctrl.AddCountermeasureEffectMapping,
		update:       c.ctrl.UpdateCountermeasureEffectMapping,
		remove:       c.ctrl.RemoveCountermeasureEffectMapping,
		clear:        c.ctrl.ClearCountermeasureEffectMappings,
	})
}

func (c *CLI) showAssessmentReport(ctx context.Context, proj *controller.ProjectView, title string, target string, withCM bool) {
	c.printMenuPath(proj, c.T("main_menu"), c.T("results_reports"), title)
	viewSet, err := c.ctrl.GetAssessmentTables(ctx, proj.ID, target, withCM)
	if err != nil {
		fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
		return
	}
	c.renderAssessmentViewSet(ctx, proj, viewSet, target, withCM)
}

func (c *CLI) resultsAndExportFlow(ctx context.Context, proj *controller.ProjectView) {
	for !c.closed {
		suffixWithout := fmt.Sprintf("%s %s", c.T("without"), c.T("countermeasures"))
		suffixWith := fmt.Sprintf("%s %s", c.T("with"), c.T("countermeasures"))

		titlePreProb := fmt.Sprintf("%s %s", c.T("occurrence_probability"), suffixWithout)
		titlePreSev := fmt.Sprintf("%s %s", c.T("consequence_severity"), suffixWithout)
		titlePostProb := fmt.Sprintf("%s %s", c.T("occurrence_probability"), suffixWith)
		titlePostSev := fmt.Sprintf("%s %s", c.T("consequence_severity"), suffixWith)
		titlePreMatrix := fmt.Sprintf("%s %s", c.T("criticality_matrix"), suffixWithout)
		titlePostMatrix := fmt.Sprintf("%s %s", c.T("criticality_matrix"), suffixWith)
		titleConsolidated := c.T("consolidated_project_report")

		opts := []menuOption{
			{Key: "1", Label: titlePreProb},
			{Key: "2", Label: titlePreSev},
			{Key: "3", Label: titlePostProb},
			{Key: "4", Label: titlePostSev},
			{Key: "5", Label: titlePreMatrix},
			{Key: "6", Label: titlePostMatrix},
			{Key: "7", Label: titleConsolidated},
		}
		choice, ok := c.showMenu(proj, opts, c.T("main_menu"), c.T("results_reports"))
		if !ok {
			if c.closed {
				return
			}
			continue
		}

		switch choice {
		case "1":
			c.showAssessmentReport(ctx, proj, titlePreProb, targetMode, false)
		case "2":
			c.showAssessmentReport(ctx, proj, titlePreSev, targetEffect, false)
		case "3":
			c.showAssessmentReport(ctx, proj, titlePostProb, targetMode, true)
		case "4":
			c.showAssessmentReport(ctx, proj, titlePostSev, targetEffect, true)
		case "5":
			c.printMenuPath(proj, c.T("main_menu"), c.T("results_reports"), titlePreMatrix)
			c.renderCriticalityMatrix(ctx, proj, false)
		case "6":
			c.printMenuPath(proj, c.T("main_menu"), c.T("results_reports"), titlePostMatrix)
			c.renderCriticalityMatrix(ctx, proj, true)
		case "7":
			c.printMenuPath(proj, c.T("main_menu"), c.T("results_reports"), titleConsolidated)
			c.runExportSubmenu(func(formatKey string) (string, error) {
				return c.ctrl.Export(ctx, proj.ID, formatKey, targetFull, false)
			})
		case "0":
			return
		}
	}
}

func (c *CLI) printExpertList(proj *controller.ProjectView) {
	if len(proj.Experts) <= 1 {
		return
	}
	fmt.Println("  " + colorDim + c.T("experts") + colorReset)
	for i, exp := range proj.Experts {
		fmt.Printf("  [%d] %s%s%s (%s: %.1f)\n",
			i+1, colorBold, exp.Name, colorReset, c.T("weight"), exp.Weight)
	}
	fmt.Println()
}

func (c *CLI) confirmDelete(itemName string, warningMsg string) bool {
	if warningMsg != "" {
		fmt.Printf("\n  "+colorRed+colorBold+"%s"+colorReset+"\n", warningMsg)
	}
	fmt.Printf("  "+colorRed+"%s '"+colorBold+"%s"+colorReset+colorRed+"'?"+colorReset+"\n", c.T("confirm_delete"), itemName)
	fmt.Printf("  -> %s 'delete', %s: ", c.T("confirm_type"), c.T("press_enter_to_cancel"))

	input := c.readString()
	if strings.EqualFold(input, "delete") {
		return true
	}
	c.printCancelled()
	return false
}

func (c *CLI) printCancelled() {
	if !c.closed {
		fmt.Println("  " + colorDim + c.T("operation_cancelled") + colorReset)
	}
}

func (c *CLI) exitApp() {
	if !c.closed {
		c.closed = true
		fmt.Println("\n  " + colorYellow + c.T("exit") + colorReset)
	}
}

func (c *CLI) showNoticeAndAwait(msgKey string) {
	noticeLabel := c.T("notice")
	msgText := c.T(msgKey)
	fmt.Printf("  %s[!] %s: %s%s\n\n", colorYellow, noticeLabel, msgText, colorReset)
	c.runBackExitMenu()
}

func (c *CLI) renderAssessmentViewSet(ctx context.Context, proj *controller.ProjectView, viewSet *controller.AssessmentTableViewSet, target string, withCM bool) {
	if viewSet == nil {
		return
	}
	if viewSet.RequiresCountermeasures && !viewSet.HasCountermeasures {
		c.showNoticeAndAwait("countermeasures_required")
		return
	}
	if viewSet.RequiresIntrusionModes {
		c.showNoticeAndAwait("intrusion_modes_required")
		return
	}
	if viewSet.RequiresEffects {
		c.showNoticeAndAwait("effects_required")
		return
	}
	for _, notice := range viewSet.Notices {
		fmt.Println("  " + colorYellow + notice + colorReset)
	}
	c.printExpertList(proj)
	if len(viewSet.Tables) == 0 {
		c.showNoticeAndAwait("no_data")
		return
	}
	if len(proj.Experts) <= 1 {
		fmt.Println()
	}
	for tblIdx, tbl := range viewSet.Tables {
		if tblIdx > 0 {
			fmt.Println()
		}
		if tbl.Title != "" {
			fmt.Println("  " + colorBold + tbl.Title + colorReset)
		}
		c.drawAssessmentGrid(proj, tbl)
	}
	fmt.Println()
	c.runExportSubmenu(func(formatKey string) (string, error) {
		return c.ctrl.Export(ctx, proj.ID, formatKey, target, withCM)
	})
}

func (c *CLI) runBackExitMenu() {
	opts := []menuOption{{Key: "0", Label: c.T("back")}}
	for !c.closed {
		choice, ok := c.showMenu(nil, opts)
		if ok && choice == "0" {
			return
		}
	}
}

func (c *CLI) drawAssessmentGrid(proj *controller.ProjectView, tbl controller.AssessmentTableView) {
	experts := proj.Experts
	multiExpert := len(experts) > 1

	headerText := c.T("intrusion_mode")
	if tbl.ItemHeaderKey == "effect" {
		headerText = c.T("effect")
	}

	itemW := runeLen(headerText) + 4
	for _, row := range tbl.Rows {
		itemW = max(itemW, runeLen(row.Name)+2)
	}
	itemW = min(itemW, 50)
	itemInner := itemW - 2
	scoreHeader := c.T("score")
	if multiExpert {
		scoreHeader = c.T("average")
	}
	scoreW := max(runeLen(scoreHeader)+2, 3)
	if multiExpert {
		scoreW = max(scoreW, runeLen(strconv.Itoa(len(experts)))+2)
	}
	for _, row := range tbl.Rows {
		scoreW = max(scoreW, runeLen(row.Average.Formatted)+2)
		if !multiExpert {
			continue
		}
		for i := 0; i < len(experts) && i < len(row.PerExpert); i++ {
			scoreW = max(scoreW, runeLen(row.PerExpert[i].Formatted)+2)
		}
	}

	cmText := c.T("countermeasure")
	cmW := 0
	if tbl.WithCM {
		cmW = runeLen(cmText) + 4
		for _, row := range tbl.Rows {
			val := row.Countermeasure
			if val == "" {
				val = "-"
			}
			cmW = max(cmW, runeLen(val)+2)
		}
		cmW = min(cmW, 40)
	}
	cmInner := cmW - 2

	nExp := len(experts)
	scoreCols := 1
	scoreSpan := scoreW
	if multiExpert {
		scoreCols = nExp + 1
		scoreSpan = scoreCols*scoreW + nExp
	}

	leftWidths := make([]int, 0, 2)
	leftWidths = append(leftWidths, itemW)
	if tbl.WithCM {
		leftWidths = append(leftWidths, cmW)
	}
	topWidths := append(append([]int(nil), leftWidths...), scoreSpan)
	bodyWidths := make([]int, 0, len(leftWidths)+scoreCols)
	bodyWidths = append(bodyWidths, leftWidths...)
	for i := 0; i < scoreCols; i++ {
		bodyWidths = append(bodyWidths, scoreW)
	}

	fmt.Println(gridBorder("┌", "┬", "┐", topWidths))
	if tbl.WithCM {
		fmt.Printf("  │%s│%s│%s│\n", centerText(headerText, itemW), centerText(cmText, cmW), centerText(c.T("score"), scoreSpan))
	} else {
		fmt.Printf("  │%s│%s│\n", centerText(headerText, itemW), centerText(c.T("score"), scoreSpan))
	}

	if multiExpert {
		var subDiv strings.Builder
		subDiv.WriteString("  │")
		subDiv.WriteString(strings.Repeat(" ", itemW))
		if tbl.WithCM {
			subDiv.WriteString("│")
			subDiv.WriteString(strings.Repeat(" ", cmW))
		}
		subDiv.WriteString("├")
		for i := 0; i < nExp; i++ {
			subDiv.WriteString(strings.Repeat("─", scoreW))
			subDiv.WriteString("┼")
		}
		subDiv.WriteString(strings.Repeat("─", scoreW))
		subDiv.WriteString("┤")
		fmt.Println(subDiv.String())

		var hdr strings.Builder
		hdr.WriteString("  │")
		hdr.WriteString(strings.Repeat(" ", itemW))
		if tbl.WithCM {
			hdr.WriteString("│")
			hdr.WriteString(strings.Repeat(" ", cmW))
		}
		hdr.WriteString("│")
		for i := 0; i < nExp; i++ {
			hdr.WriteString(centerText(strconv.Itoa(i+1), scoreW))
			hdr.WriteString("│")
		}
		hdr.WriteString(centerText(c.T("average"), scoreW))
		hdr.WriteString("│")
		fmt.Println(hdr.String())
	}

	fmt.Println(gridBorder("├", "┼", "┤", bodyWidths))

	emptyScoreCell := strings.Repeat(" ", scoreW)
	for _, row := range tbl.Rows {
		nameLines := wrapTokens(strings.Fields(row.Name), " ", itemInner)
		var cmLines []string
		if tbl.WithCM {
			cmVal := row.Countermeasure
			if cmVal == "" {
				cmVal = "-"
			}
			cmLines = wrapTokens(strings.Fields(cmVal), " ", cmInner)
		}
		rowHeight := max(len(nameLines), len(cmLines))

		scoreVals := make([]string, scoreCols)
		if multiExpert {
			for i := 0; i < nExp; i++ {
				if i < len(row.PerExpert) {
					scoreVals[i] = row.PerExpert[i].Formatted
				} else {
					scoreVals[i] = "-"
				}
			}
			scoreVals[nExp] = row.Average.Formatted
		} else {
			scoreVals[0] = row.Average.Formatted
		}

		for lineIdx := 0; lineIdx < rowHeight; lineIdx++ {
			nameLine := ""
			if lineIdx < len(nameLines) {
				nameLine = nameLines[lineIdx]
			}
			fmt.Printf("  │ %s │", leftAlignText(nameLine, itemInner))
			if tbl.WithCM {
				cmLine := ""
				if lineIdx < len(cmLines) {
					cmLine = cmLines[lineIdx]
				}
				fmt.Printf(" %s │", leftAlignText(cmLine, cmInner))
			}

			for _, val := range scoreVals {
				if lineIdx == 0 {
					fmt.Printf("%s│", centerText(val, scoreW))
				} else {
					fmt.Printf("%s│", emptyScoreCell)
				}
			}
			fmt.Println()
		}
	}

	fmt.Println(gridBorder("└", "┴", "┘", bodyWidths))
}

func gridBorder(left, mid, right string, widths []int) string {
	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(left)
	for i, w := range widths {
		if i > 0 {
			b.WriteString(mid)
		}
		b.WriteString(strings.Repeat("─", w))
	}
	b.WriteString(right)
	return b.String()
}

func hexToAnsiBg(hex string) string {
	if len(hex) == 7 && hex[0] == '#' {
		r, errR := strconv.ParseUint(hex[1:3], 16, 8)
		g, errG := strconv.ParseUint(hex[3:5], 16, 8)
		b, errB := strconv.ParseUint(hex[5:7], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
			fg := "\033[38;2;255;255;255m"
			if lum > 160 {
				fg = "\033[38;2;0;0;0m"
			}
			return fmt.Sprintf("\033[48;2;%d;%d;%dm%s", r, g, b, fg)
		}
	}
	return bgGreen
}

func (c *CLI) renderCriticalityMatrix(ctx context.Context, proj *controller.ProjectView, withCM bool) {
	z := proj.MatrixSize
	if z <= 0 {
		z = 3
	}

	if len(proj.Attackers) == 0 {
		c.showNoticeAndAwait("attackers_required")
		return
	}
	if len(proj.Targets) == 0 {
		c.showNoticeAndAwait("targets_required")
		return
	}
	if len(proj.IntrusionModes) == 0 {
		c.showNoticeAndAwait("intrusion_modes_required")
		return
	}
	if len(proj.Effects) == 0 {
		c.showNoticeAndAwait("effects_required")
		return
	}
	if len(proj.IntrusionEffectMappings) == 0 {
		c.showNoticeAndAwait("mappings_required")
		return
	}

	tables, err := c.ctrl.GetMatrixTables(ctx, proj.ID, withCM)
	if err != nil {
		fmt.Printf("  "+colorRed+"%v\n"+colorReset, err)
		return
	}
	if len(tables) == 0 {
		if withCM {
			c.showNoticeAndAwait("countermeasures_required")
		}
		return
	}

	for i, tbl := range tables {
		if i > 0 {
			fmt.Println()
		}
		if tbl.BlockTitle != "" {
			fmt.Println("  " + colorBold + tbl.BlockTitle + colorReset)
		}
		c.renderMatrixTable(tbl, z)
	}

	fmt.Println()
	c.runExportSubmenu(func(formatKey string) (string, error) {
		return c.ctrl.Export(ctx, proj.ID, formatKey, targetMatrix, withCM)
	})
}

func legendBadgeColors(tbl controller.MatrixExportTableView) map[string]string {
	colors := make(map[string]string, len(tbl.Legend))
	for r := 2; r < len(tbl.Cells); r++ {
		for col := 1; col < len(tbl.Cells[r]); col++ {
			cell := tbl.Cells[r][col]
			if cell.Text == "" || cell.Text == "-" {
				continue
			}
			bg := hexToAnsiBg(cell.BgColorHex)
			for _, tok := range strings.Split(cell.Text, ",") {
				num := strings.TrimSpace(tok)
				if num == "" {
					continue
				}
				if _, exists := colors[num]; !exists {
					colors[num] = bg + colorBold
				}
			}
		}
	}
	return colors
}

func renderMatrixLegend(tbl controller.MatrixExportTableView) {
	if len(tbl.Legend) == 0 {
		return
	}
	if tbl.LegendFormat != "" {
		fmt.Println("  " + colorDim + tbl.LegendFormat + colorReset)
	}
	badgeColors := legendBadgeColors(tbl)
	for _, item := range tbl.Legend {
		badgeColor := colorWhite + colorBold
		if item.Probability > 0 && item.Severity > 0 {
			if bgColor, ok := badgeColors[item.Number]; ok {
				badgeColor = bgColor
			}
		}

		pVal := fmt.Sprintf("%.2f", item.Probability)
		if math.Abs(item.Probability) < 1e-9 {
			pVal = colorBold + pVal + colorReset
		}
		sVal := fmt.Sprintf("%.2f", item.Severity)
		if math.Abs(item.Severity) < 1e-9 {
			sVal = colorBold + sVal + colorReset
		}
		fmt.Printf("  %s[%s]%s %s (%s, %s)\n",
			badgeColor,
			item.Number,
			colorReset,
			truncRunes(item.Label, 72),
			pVal,
			sVal,
		)
	}
	fmt.Println()
}

func (c *CLI) renderMatrixTable(tbl controller.MatrixExportTableView, z int) {
	renderMatrixLegend(tbl)

	if tbl.Title != "" {
		fmt.Println("  " + colorBold + tbl.Title + colorReset)
	}

	probabilityLabel := c.T("probability")
	occurrenceLabel := c.T("of_occurrence")
	severityAxisTitle := c.T("severity") + " " + c.T("of_consequences")

	axisColWidth := max(runeLen(occurrenceLabel)+4, runeLen(probabilityLabel)+4)

	cellWidth := 22
	severitySpanWidth := z*cellWidth + (z - 1)

	widths := make([]int, 1+z)
	widths[0] = axisColWidth
	for col := 1; col <= z; col++ {
		widths[col] = cellWidth
	}
	topLine := gridBorder("┌", "┬", "┐", []int{axisColWidth, severitySpanWidth})
	bodyDividerStr := gridBorder("├", "┼", "┤", widths)
	botLine := gridBorder("└", "┴", "┘", widths)

	fmt.Println(topLine)
	fmt.Printf("  │%s│%s│\n", centerText(probabilityLabel, axisColWidth), centerText(severityAxisTitle, severitySpanWidth))
	headerSeverityDivider := "  │" + strings.Repeat(" ", axisColWidth) + "│" + strings.Repeat("─", severitySpanWidth) + "│"
	fmt.Println(headerSeverityDivider)

	var headerSecondLine strings.Builder
	headerSecondLine.WriteString(fmt.Sprintf("  │%s│", centerText(occurrenceLabel, axisColWidth)))
	for cVal := 1; cVal <= z; cVal++ {
		headerSecondLine.WriteString(centerText(scaleLevelLabel(cVal, z), cellWidth))
		headerSecondLine.WriteString("│")
	}
	fmt.Println(headerSecondLine.String())
	fmt.Println(bodyDividerStr)

	for r := 0; r < z; r++ {
		rowIdx := r + 2
		pVal := z - r
		rowLabel := scaleLevelLabel(pVal, z)

		cellLines := make([][]string, z)
		bgColors := make([]string, z)
		rowHeight := 1
		for col := 0; col < z; col++ {
			colIdx := col + 1
			cellText := ""
			if rowIdx < len(tbl.Cells) && colIdx < len(tbl.Cells[rowIdx]) {
				cell := tbl.Cells[rowIdx][colIdx]
				cellText = cell.Text
				bgColors[col] = cell.BgColorHex
			}
			var tokens []string
			if cellText != "" && cellText != "-" {
				parts := strings.Split(cellText, ",")
				tokens = make([]string, 0, len(parts))
				for _, tok := range parts {
					tokens = append(tokens, strings.TrimSpace(tok))
				}
			}
			cellLines[col] = wrapTokens(tokens, ", ", cellWidth-2)
			rowHeight = max(rowHeight, len(cellLines[col]))
		}

		for lineIdx := 0; lineIdx < rowHeight; lineIdx++ {
			axisLabel := ""
			if lineIdx == 0 {
				axisLabel = rowLabel
			}
			fmt.Printf("  │%s│", centerText(axisLabel, axisColWidth))

			for col := 0; col < z; col++ {
				cellColor := hexToAnsiBg(bgColors[col])

				text := ""
				if lineIdx < len(cellLines[col]) {
					text = cellLines[col][lineIdx]
				}
				fmt.Printf(" %s%s%s%s │", cellColor, colorBold, centerText(text, cellWidth-2), colorReset)
			}
			fmt.Println()
		}

		if r < z-1 {
			fmt.Println(bodyDividerStr)
		}
	}

	fmt.Println(botLine)

	if tbl.ZeroCriticalityNote != "" {
		fmt.Printf("  %s%s%s\n", colorWhite+colorBold, tbl.ZeroCriticalityNote, colorReset)
	}
}

func parseWeightInput(input string) (float64, error) {
	input = strings.ReplaceAll(input, ",", ".")
	val, err := strconv.ParseFloat(strings.TrimSpace(input), 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, strconv.ErrSyntax
	}
	return val, nil
}

func (c *CLI) readScoreInput(prompt string, maxScale float64) (float64, bool) {
	for !c.closed {
		fmt.Print(prompt)
		input := c.readString()
		if c.closed || input == "" {
			return 0, false
		}
		val, err := parseWeightInput(input)
		if err != nil || val < 0.0 || val > maxScale {
			fmt.Println("  " + colorRed + c.T("invalid_selection") + colorReset)
			continue
		}
		return val, true
	}
	return 0, false
}

func toScoreRows[T any](items []T, convert func(T) scoreRow) []scoreRow {
	rows := make([]scoreRow, len(items))
	for i, item := range items {
		rows[i] = convert(item)
	}
	return rows
}

func (c *CLI) scoreContextSuffix(rowTypeLabel, rowName, expName string, rowCount, expCount int) string {
	var contextStr string
	if rowCount > 1 {
		contextStr += fmt.Sprintf(" %s %s '%s'", c.T("for"), rowTypeLabel, highlightInputContext(rowName))
	}
	if expCount > 1 {
		contextStr += fmt.Sprintf(" %s %s '%s'", c.T("by"), c.T("expert"), highlightInputContext(expName))
	}
	return contextStr
}

func (c *CLI) promptScoresLoop(
	header string,
	rowTypeLabel string,
	rows []scoreRow,
	experts []controller.ExpertView,
	readCell func(rowID, expID, contextStr string) (val float64, store bool, cont bool),
) (map[string]map[string]float64, bool) {
	if c.closed {
		return nil, false
	}
	if header == "" {
		fmt.Println()
	} else {
		fmt.Println(header)
	}
	scores := make(map[string]map[string]float64, len(rows))
	firstPrompt := true
	for _, row := range rows {
		scores[row.ID] = make(map[string]float64, len(experts))
		for _, exp := range experts {
			if c.closed {
				return nil, false
			}
			if !firstPrompt {
				fmt.Println()
			}
			firstPrompt = false

			contextStr := c.scoreContextSuffix(rowTypeLabel, row.Name, exp.Name, len(rows), len(experts))
			val, store, cont := readCell(row.ID, exp.ID, contextStr)
			if !cont || c.closed {
				return nil, false
			}
			if store {
				scores[row.ID][exp.ID] = val
			}
		}
	}
	return scores, true
}

func (c *CLI) promptNewScores(
	promptKey string,
	itemLabel string,
	rowTypeLabel string,
	rows []scoreRow,
	experts []controller.ExpertView,
	maxScale float64,
) (map[string]map[string]float64, bool) {
	promptPrefix := colorGreen + colorBold + "-> " + c.T(promptKey) + colorReset + " " + c.T("for")
	cancelHint := c.T("press_enter_to_cancel")
	return c.promptScoresLoop("", rowTypeLabel, rows, experts, func(_, _, contextStr string) (float64, bool, bool) {
		prompt := fmt.Sprintf("  %s '%s%s%s'%s (0 - %.0f, %s): ", promptPrefix, colorBold, itemLabel, colorReset, contextStr, maxScale, cancelHint)
		val, ok := c.readScoreInput(prompt, maxScale)
		if !ok {
			c.printCancelled()
			return 0, false, false
		}
		return val, true, true
	})
}

func (c *CLI) promptEditScores(
	metricLabel string,
	itemLabel string,
	rowTypeLabel string,
	rows []scoreRow,
	experts []controller.ExpertView,
	currentScores map[string]map[string]float64,
	maxScale float64,
) (map[string]map[string]float64, bool) {
	header := "\n  " + colorCyan + "-> " + c.T("reenter") + " " + metricLabel + " " + c.T("scores") + ":" + colorReset
	return c.promptScoresLoop(header, rowTypeLabel, rows, experts, func(rowID, expID, contextStr string) (float64, bool, bool) {
		curScStr := "-"
		curSc, hasCurSc := currentScores[rowID][expID]
		if hasCurSc {
			curScStr = fmt.Sprintf("%.2f", curSc)
		}
		prompt := fmt.Sprintf("    %s '%s%s%s'%s (%s %s, 0 - %.0f): ",
			metricLabel, colorBold, itemLabel, colorReset, contextStr, c.T("current"), curScStr, maxScale)
		val, ok := c.readScoreInput(prompt, maxScale)
		if c.closed {
			return 0, false, false
		}
		if ok {
			return val, true, true
		}
		return curSc, hasCurSc, true
	})
}

func (c *CLI) runExportSubmenu(exportFn func(formatKey string) (string, error)) {
	options := c.ctrl.GetExportOptions()
	menuItems := make([]menuOption, 0, len(options)+1)
	for _, opt := range options {
		label := fmt.Sprintf("%s %s", c.T("export"), strings.ToUpper(opt.Label))
		menuItems = append(menuItems, menuOption{Key: opt.Key, Label: label})
	}
	menuItems = append(menuItems, menuOption{Key: "0", Label: c.T("back")})

	for !c.closed {
		expChoice, ok := c.showMenu(nil, menuItems)
		if !ok {
			if c.closed {
				break
			}
			continue
		}
		if expChoice == "0" {
			break
		}

		path, errExp := exportFn(expChoice)
		if errExp != nil {
			fmt.Printf("  "+colorRed+"%s: %v\n\n"+colorReset, c.T("export_failed"), errExp)
		} else {
			fmt.Println("\n  " + colorBold + c.T("report_generated") + colorReset)
			fmt.Println()
			fmt.Printf("  %s: %s\n\n", c.T("report_file"), path)
		}
	}
}

func (c *CLI) readString() string {
	if c.closed {
		return ""
	}
	str, err := c.reader.ReadString('\n')
	if err != nil {
		if trimmed := strings.TrimSpace(str); len(trimmed) > 0 {
			return trimmed
		}
		c.exitApp()
		return ""
	}
	return strings.TrimSpace(str)
}

func (c *CLI) promptForNewName(proj *controller.ProjectView, currentName string, promptKey string, sections ...string) (string, bool) {
	c.printMenuPath(proj, sections...)
	fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%s"+colorReset+"\n", c.T("current"), currentName)
	fmt.Print("  " + c.T(promptKey) + " " + c.T("press_enter_to_cancel") + ": ")

	newName := c.readString()
	if newName == "" {
		c.printCancelled()
		return "", false
	}
	return newName, true
}

func (c *CLI) readWeightInput(prompt string) (float64, bool) {
	for {
		fmt.Print(prompt)

		weightStr := c.readString()
		if weightStr == "" {
			c.printCancelled()
			return 0, false
		}

		w, err := parseWeightInput(weightStr)
		if err != nil || w < 0.0 || w > 1.0 {
			fmt.Println("  " + colorRed + c.T("invalid_selection") + colorReset)
			continue
		}
		return w, true
	}
}

func (c *CLI) promptForNewWeight(proj *controller.ProjectView, currentWeight float64, sections ...string) (float64, bool) {
	c.printMenuPath(proj, sections...)
	fmt.Printf("  "+colorDim+"%s:"+colorReset+" "+colorBold+"%.2f"+colorReset+"\n", c.T("current"), currentWeight)
	prompt := "  " + c.T("enter_new_weight") + " (0.00 - 1.00) " + c.T("press_enter_to_cancel") + ": "
	return c.readWeightInput(prompt)
}

func isDefaultInput(input string) bool {
	return strings.TrimSpace(input) == "+"
}

func (c *CLI) readNameWithDefault(defaultName string) (string, bool) {
	fmt.Printf("  "+colorGreen+colorBold+"-> "+c.T("enter_name")+colorReset+" (%s '%s', %s): ", c.T("type_plus_to_use"), defaultName, c.T("press_enter_to_cancel"))
	name := c.readString()
	if name == "" {
		c.printCancelled()
		return "", false
	}
	if isDefaultInput(name) {
		return defaultName, true
	}
	return name, true
}

func (c *CLI) confirmDeleteInContext(proj *controller.ProjectView, itemName string, warningMsg string, sections ...string) bool {
	c.printMenuPath(proj, sections...)
	return c.confirmDelete(itemName, warningMsg)
}

type scoreRow struct {
	ID   string
	Name string
}

func (c *CLI) printScoreMatrix(label string, rows []scoreRow, experts []controller.ExpertView, getScore func(rowID, expertID string) (float64, bool)) {
	formatRow := func(rowID string) string {
		scores := make([]string, 0, len(experts))
		for _, exp := range experts {
			scStr := "-"
			if sc, has := getScore(rowID, exp.ID); has {
				scStr = fmt.Sprintf("%.2f", sc)
			}
			scores = append(scores, scStr)
		}
		return strings.Join(scores, " | ")
	}

	header := label + " " + c.T("scores")
	if len(rows) == 1 {
		fmt.Printf("  %s: %s\n\n", colorDim+header+colorReset, formatRow(rows[0].ID))
		return
	}

	fmt.Println("  " + colorDim + header + ":" + colorReset)
	for _, row := range rows {
		fmt.Printf("    %s%s%s: %s\n", colorBold, row.Name, colorReset, formatRow(row.ID))
	}
	fmt.Println()
}

type menuOption struct {
	Key   string
	Label string
}

func (c *CLI) showMenu(proj *controller.ProjectView, options []menuOption, sections ...string) (string, bool) {
	return c.showMenuPrompt(proj, "", "", options, sections...)
}

func (c *CLI) showMenuPrompt(proj *controller.ProjectView, title string, prompt string, options []menuOption, sections ...string) (string, bool) {
	if len(sections) > 0 {
		c.printMenuPath(proj, sections...)
	}
	if title != "" {
		fmt.Println("  " + colorDim + title + colorReset)
	}

	hasZero := false
	hasQ := false
	for _, opt := range options {
		if opt.Key == "0" {
			hasZero = true
		}
		if opt.Key == "q" || opt.Key == "Q" {
			hasQ = true
		}
	}

	finalOptions := make([]menuOption, 0, len(options)+2)
	finalOptions = append(finalOptions, options...)

	if !hasZero && proj != nil {
		finalOptions = append(finalOptions, menuOption{Key: "0", Label: c.T("back")})
	}
	if !hasQ {
		finalOptions = append(finalOptions, menuOption{Key: "q", Label: c.T("exit")})
	}

	lookup := make(map[string]string, len(finalOptions))
	for _, opt := range finalOptions {
		lookup[opt.Key] = opt.Key
		fmt.Printf("  "+colorYellow+"[%s]"+colorReset+" %s\n", opt.Key, opt.Label)
	}

	pText := c.T("select")
	if prompt != "" {
		fmt.Print("\n  " + colorGreen + colorBold + "-> " + pText + colorReset + " " + prompt + ": ")
	} else {
		fmt.Print("\n  " + colorGreen + colorBold + "-> " + pText + ": " + colorReset)
	}

	input := c.readString()
	if c.closed {
		return "", false
	}
	if strings.EqualFold(input, "q") {
		c.exitApp()
		return "", false
	}
	key, ok := lookup[input]
	if !ok {
		fmt.Println("\n  " + colorRed + c.T("invalid_selection") + colorReset)
		return "", false
	}
	return key, true
}

func (c *CLI) selectFromList(proj *controller.ProjectView, title string, prompt string, items []string, sections ...string) (int, bool) {
	opts := make([]menuOption, len(items))
	for i, item := range items {
		opts[i] = menuOption{
			Key:   strconv.Itoa(i + 1),
			Label: item,
		}
	}

	key, ok := c.showMenuPrompt(proj, title, prompt, opts, sections...)
	if !ok {
		return -1, false
	}
	if key == "0" {
		return 0, true
	}
	idx, err := strconv.Atoi(key)
	if err != nil {
		return -1, false
	}
	return idx, true
}

func highlightInputContext(name string) string {
	return colorYellow + colorBold + name + colorReset
}

func truncRunes(s string, l int) string {
	if l <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= l {
		return s
	}
	if l <= 3 {
		return string(r[:l])
	}
	return string(r[:l-3]) + "..."
}

func centerText(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	left := (width - len(r)) / 2
	right := width - len(r) - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

func leftAlignText(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	return s + strings.Repeat(" ", width-len(r))
}

func wrapTokens(tokens []string, separator string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	if len(tokens) == 0 {
		return []string{"-"}
	}

	lines := make([]string, 0)
	current := ""

	for _, token := range tokens {
		if runeLen(token) > width {
			token = truncRunes(token, width)
		}

		if current == "" {
			current = token
			continue
		}

		candidate := current + separator + token
		if runeLen(candidate) <= width {
			current = candidate
			continue
		}

		lines = append(lines, current)
		current = token
	}

	if current != "" {
		lines = append(lines, current)
	}
	if len(lines) == 0 {
		return []string{"-"}
	}
	return lines
}

func runeLen(s string) int {
	return len([]rune(s))
}

func scaleLevelLabel(value int, max int) string {
	if value <= 1 {
		return "1"
	}
	if value >= max {
		return strconv.Itoa(max)
	}
	return strconv.Itoa(value)
}

func hasDuplicateName[T any](items []T, name string, excludeID string, getName func(T) string, getID func(T) string) bool {
	target := strings.TrimSpace(name)
	for _, item := range items {
		if excludeID != "" && getID != nil && getID(item) == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(getName(item)), target) {
			return true
		}
	}
	return false
}

func hasMappingPair[T any](items []T, id1, id2 string, getPair func(T) (string, string)) bool {
	for _, item := range items {
		a, b := getPair(item)
		if a == id1 && b == id2 {
			return true
		}
	}
	return false
}

func projectName(p *controller.ProjectView) string {
	if p == nil {
		return ""
	}
	return p.Name
}

func scoreLookup(scores map[string]map[string]float64) func(rowID, expID string) (float64, bool) {
	return func(rowID, expID string) (float64, bool) {
		sc, has := scores[rowID][expID]
		return sc, has
	}
}

func appendSection(sections []string, extra string) []string {
	res := make([]string, 0, len(sections)+1)
	res = append(res, sections...)
	return append(res, extra)
}
