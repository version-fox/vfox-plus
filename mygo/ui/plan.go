// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// The plan: a preview of what a set of plugins and versions would do, which runs nothing, and the button that queues it as one run
// that can be cancelled and undone as a whole (docs/en/dev/ui-spec.md#plan-a-preview).

package ui

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// planMods and planKey open the plan.
var (
	planMods = mui.Alt
	planKey  = mui.KeyP
)

// planWidth is the widest that the dialog of the plan gets, in dp, and planActionsGap the gap between its buttons (the kit's dialog
// puts them 8 dp apart), which the width that a step needs is measured with.
const (
	planWidth      = 680
	planActionsGap = 8
)

// parsePlanLines reads the entries of the field of the plan: a plugin on each line, or several on one, separated by spaces or
// commas, each `plugin` or `plugin@version`; blank lines and those that start with # are left out.
func parsePlanLines(text string) []state.PlanEntry {
	var entries []state.PlanEntry
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, word := range strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\r' }) {
			sdk, version, _ := strings.Cut(word, "@")
			if sdk != "" {
				entries = append(entries, state.PlanEntry{Sdk: sdk, Version: version})
			}
		}
	}
	return entries
}

// planNames are the plugins picked in the registry, which a binding follows.
func (a *App) planNames() []string { return strings.Fields(a.pages.planPicked.Get()) }

// togglePlan picks the plugin for the plan, or lets it go.
func (a *App) togglePlan(name string) {
	names := strings.Fields(a.pages.planPicked.Peek())
	if i := slices.Index(names, name); i >= 0 {
		names = slices.Delete(names, i, i+1)
	} else {
		names = append(names, name)
	}
	a.pages.planPicked.Set(strings.Join(names, " "))
}

// planHere opens the plan on the registry, with the plugins that are picked in it.
func (a *App) planHere() {
	if a.shell.destination.Peek() == destToolchain && a.shell.registry.Peek() {
		a.askPlan(a.model())
	}
}

// useChoice is the value of the choice of where the versions of a plan are used.
const (
	useNowhere = "none"
	useGlobal  = "global"
	useProject = "project:"
)

// askPlan asks which plugins and versions to preview, and shows what applying them would do.
func (a *App) askPlan(model *state.EnvModel) {
	picked := a.planNames()
	a.env.ShowDialog("plan", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		text := mui.NewSignal(strings.Join(picked, "\n"))
		scope := mui.NewSignal(useNowhere)
		stage := mui.NewSignal(false)
		plan := mui.NewStore(state.Plan{})
		compute := func() {
			entries := parsePlanLines(text.Peek())
			choice := scope.Peek()
			for i := range entries {
				switch {
				case choice == useGlobal && entries[i].Version != "":
					entries[i].Scope = core.UseScopeGlobal
				case strings.HasPrefix(choice, useProject) && entries[i].Version != "":
					entries[i].Scope, entries[i].Project = core.UseScopeProject, strings.TrimPrefix(choice, useProject)
				}
			}
			plan.Set(model.PlanFor(entries))
			stage.Set(true)
		}
		choices := func() []kit.Choice {
			list := []kit.Choice{{Value: useNowhere, Label: a.T("planUseNowhere")}, {Value: useGlobal, Label: a.T("planUseGlobal")}}
			for _, view := range a.projectViews(model) {
				list = append(list, kit.Choice{Value: useProject + view.ref.Path, Label: a.T("planUseProject", "name", view.ref.Name())})
			}
			return list
		}
		edit := func() {
			mui.ScrollView().Style(s.Grow(1)).Children(func() {
				mui.Column().Style(s.Gap(gapM), s.Align(s.Stretch)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{ID: "plan-text", Label: a.T("planEntries"), Hint: "nodejs@22\njava@21", AutoFocus: true, Text: text, Lines: 4, MaxLines: 10, Monospace: true}
					})
					kit.Dropdown(k, func() kit.DropdownSpec {
						return kit.DropdownSpec{ID: "plan-scope", Value: scope.Get(), Choices: choices(), OnSelect: scope.Set, Width: kit.DialogContentWidth(k, planWidth)}
					})
				})
			})
		}
		preview := func() {
			mui.ScrollView().Style(s.Grow(1)).Children(func() {
				mui.Column().Style(s.Gap(gapXS)).Children(func() { a.planBody(k, plan.Peek()) })
			})
		}
		// The buttons of the steps, which the width that the dialog needs for a step is measured from (pages.StepRoom).
		var cancelButton, backButton, previewButton, applyButton mui.Element
		buttonsWidth := func() float32 {
			if stage.Peek() {
				return pages.RowWidth(planActionsGap, cancelButton, backButton, applyButton)
			}
			return pages.RowWidth(planActionsGap, cancelButton, previewButton)
		}
		return kit.DialogSpec{
			Icon: "plan", TitleFunc: func() string { return a.T("planTitle") }, MaxWidth: planWidth, Tall: true,
			Content: func() {
				// The field and what the plan comes to are the two steps of one flow: the preview comes in from the end, and the field again from
				// the start, on the spring of a view that gives way to the details of its list (kit.SwitchView; docs/en/dev/design-system.md#motion).
				// The dialog does not clip what moves in it, so the view does. A dialog is as wide as what it holds, which is the field in the
				// one step and the buttons, or the lines of the plan, in the other: it goes from the width of the one to that of the other on
				// the default spatial spring, and does not jump (pages.StepRoom).
				side := func() float32 {
					if stage.Get() {
						return 1
					}
					return -1
				}
				pages.StepRoom(k, stage.Get, func() float32 { return kit.DialogContentWidth(k, planWidth) }, buttonsWidth, func() mui.Element {
					return kit.SwitchView(k, kit.SharedAxisX, side, stage.Get, func(previewing bool) {
						if previewing {
							preview()
							return
						}
						edit()
					}).Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Overflow(s.ClipX))
				})
			},
			// The buttons that change with the step swap as the rows of a list do: one grows in as the other collapses out, while it
			// fades (pages.Crossfade).
			Actions: []func(){
				func() {
					cancelButton = kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					mui.Show(stage.Get, func() {
						backButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "plan-back", Kind: kit.TextButton, Icon: "back", Label: a.T("actionBack"), OnClick: func() { stage.Set(false) }}
						}).Style(pages.Crossfade(k))
					})
				},
				func() {
					mui.Show(func() bool { return !stage.Get() }, func() {
						previewButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-preview", Kind: kit.FilledButton, Icon: "plan", Label: a.T("planPreview"),
								Disabled: len(parsePlanLines(text.Get())) == 0, OnClick: compute,
							}
						}).Style(pages.Crossfade(k))
					})
					mui.Show(stage.Get, func() {
						applyButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-apply", Kind: kit.FilledButton, Icon: "check", Label: a.T("planApply"),
								Disabled: plan.Get().Empty() || a.readOnly(model), OnClick: func() {
									closeDialog()
									a.applyPlan(model, plan.Peek())
								},
							}
						}).Style(pages.Crossfade(k))
					})
				},
			},
		}
	})
}

// planBody shows what the plan would do, in the order that it does it: the plugins, the versions, what is put in effect, the
// variables that change, what may stand in the way, what cannot be done, and the commands that it queues. The plan is the one that was
// worked out, which does not change while it is shown (the view is made for it, kit.SwitchView); what is said of it follows the language.
func (a *App) planBody(k kit.Ctx, plan state.Plan) {
	cs := k.Colors()
	line := func(id string, text func() string, color kit.Color) {
		kit.Label(k, text, kit.Type(kit.BodyMedium), color, kit.Breakable(), kit.Selectable()).Key(id).Style(s.Margin(0, gapL, 0, gapL))
	}
	section := func(title string) { kit.GroupHeader(k, func() string { return a.T(title) }, nil) }
	if len(plan.Plugins) > 0 {
		section("planPlugins")
		for _, one := range plan.Plugins {
			line("plugin:"+one.Name, func() string {
				if one.Added {
					return a.T("planPluginHave", "name", one.Name)
				}
				return a.T("planPluginAdd", "name", one.Name, "source", cmpOr(sourceOf(one.Source), a.T("planRegistry")))
			}, cs.OnSurface)
		}
	}
	if len(plan.Versions) > 0 {
		section("planVersions")
		for _, one := range plan.Versions {
			name := one.Sdk + "@" + one.Version
			line("version:"+name, func() string {
				text := a.T("planVersionInstall", "name", name)
				switch {
				case one.Alias != "":
					text = a.T("planVersionAlias", "name", name, "version", one.Alias)
				case one.Installed:
					text = a.T("planVersionHave", "name", name)
				}
				if len(one.UsedBy) > 0 {
					names := make([]string, len(one.UsedBy))
					for i, path := range one.UsedBy {
						names[i] = state.ProjectRef{Path: path}.Name()
					}
					text += " " + a.T("planUsedBy", "projects", strings.Join(names, a.T("listSeparator")))
				}
				return text
			}, cs.OnSurface)
		}
	}
	if len(plan.Uses) > 0 {
		section("planUses")
		for _, one := range plan.Uses {
			color := cs.OnSurface
			if one.Same {
				color = cs.OnSurfaceVariant
			}
			line("use:"+one.Command, func() string {
				where := a.T("planScopeGlobal")
				if one.Scope == core.UseScopeProject {
					where = a.T("planScopeProject", "name", state.ProjectRef{Path: one.Project}.Name())
				}
				if one.Same {
					return a.T("planUseSame", "sdk", one.Sdk, "where", where, "version", one.Version)
				}
				// A version that is named already and not in effect, such as one that is not installed, is used, and does not change into
				// itself.
				if one.Was == one.Version {
					return a.T("planUseWrite", "sdk", one.Sdk, "where", where, "version", one.Version)
				}
				return a.T("planUseChange", "sdk", one.Sdk, "where", where, "was", dash(one.Was), "now", one.Version)
			}, color)
		}
	}
	if len(plan.Env) > 0 {
		section("planEnvironment")
		bySdk := map[string][]string{}
		var order []string
		for _, one := range plan.Env {
			if _, ok := bySdk[one.Sdk]; !ok {
				order = append(order, one.Sdk)
			}
			bySdk[one.Sdk] = append(bySdk[one.Sdk], one.Variable)
		}
		for _, sdk := range order {
			line("env:"+sdk, func() string { return a.T("planEnv", "sdk", sdk, "variables", strings.Join(bySdk[sdk], ", ")) }, cs.OnSurface)
		}
	}
	if len(plan.Conflicts) > 0 {
		section("planConflicts")
		for i, one := range plan.Conflicts {
			key := map[string]string{"shadowed": "planConflictShadowed", "system": "planConflictSystem", "linked": "planConflictLinked"}[one.Kind]
			line("conflict"+itoa(i), func() string { return a.T(key, "sdk", one.Sdk, "path", one.Path, "version", one.Version) }, cs.Error)
		}
	}
	if len(plan.Problems) > 0 {
		section("planProblems")
		for i, one := range plan.Problems {
			line("problem"+itoa(i), func() string {
				if one.Unknown {
					return one.Entry.Sdk + ": " + a.T("planUnknownPlugin", "name", one.Entry.Sdk)
				}
				return one.Entry.Sdk + ": " + one.Reason
			}, cs.Error)
		}
	}
	section("planCommands")
	if plan.Empty() {
		line("none", func() string { return a.T("planNothing") }, cs.OnSurfaceVariant)
		return
	}
	for i, command := range plan.Commands {
		a.commandCard(k, "command"+itoa(i), command.Line)
	}
}

// cmpOr is the first of the texts that is not empty.
func cmpOr(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}
	return ""
}

// applyPlan queues the plan, and says so with the button that cancels what has not run, and once it has run, with the button
// that takes it back.
func (a *App) applyPlan(model *state.EnvModel, plan state.Plan) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		a.notifyOf(model, a.T("environmentReadOnly"))
		return
	}
	run, err := model.ApplyPlan(plan)
	if err != nil {
		a.notifyOf(model, a.describeError(err))
		return
	}
	a.navigate(destTasks)
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("planQueued", "count", len(run.Tasks)), Action: a.T("actionCancel"), Where: a.elsewhere(model),
		OnAction: func() { run.Cancel(model) },
	})
	go func() {
		for _, task := range run.Tasks {
			<-task.Done()
		}
		a.post(func() {
			done := 0
			for _, task := range run.Tasks {
				if task.Status() == state.TaskSucceeded {
					done++
				}
			}
			if done == 0 {
				return
			}
			a.env.ShowSnackbar(kit.Snack{
				Text: a.T("planDone", "count", done), Action: a.T("actionUndo"), Where: a.elsewhere(model),
				OnAction: func() { a.undoPlan(model, run) },
			})
		})
	}()
}

// undoPlan takes back run, which reads what is in effect first (see state.UndoPlanRun), and says what it did.
func (a *App) undoPlan(model *state.EnvModel, run *state.PlanRun) {
	a.undoInBackground(model, func() func() {
		tasks, err := model.UndoPlan(context.Background(), run)
		return func() {
			// An undo is not all or nothing: what it took back is on the page of the tasks all the same, and what it left as it is
			// is said after that, where it stays. Where there was nothing to take back, such as after the installation of a version
			// that was there already, it says so, for the press has closed the message that held the button.
			if len(tasks) > 0 {
				a.navigate(destTasks)
			}
			switch {
			case err != nil:
				a.env.ShowSnackbar(a.stayingOf(model, a.describeError(err)))
			case len(tasks) == 0:
				a.env.ShowSnackbar(a.stayingOf(model, a.T("planUndoneNothing")))
			}
		}
	})
}
