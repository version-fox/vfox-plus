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
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planMods and planKey open the plan.
var (
	planMods = mui.Alt
	planKey  = mui.KeyP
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
						return kit.DropdownSpec{ID: "plan-scope", Value: scope.Get(), Choices: choices(), OnSelect: scope.Set, Width: kit.DialogContentWidth(k, 680)}
					})
				})
			})
		}
		preview := func() {
			mui.ScrollView().Style(s.Grow(1)).Children(func() {
				mui.Column().Style(s.Gap(gapXS)).Children(func() { a.planBody(k, plan.Get) })
			})
		}
		return kit.DialogSpec{
			Icon: "plan", TitleFunc: func() string { return a.T("planTitle") }, MaxWidth: 680, Tall: true,
			Content: func() {
				mui.Show(func() bool { return !stage.Get() }, edit)
				mui.Show(stage.Get, preview)
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					mui.Show(stage.Get, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "plan-back", Kind: kit.TextButton, Icon: "back", Label: a.T("actionBack"), OnClick: func() { stage.Set(false) }}
						})
					})
				},
				func() {
					mui.Show(func() bool { return !stage.Get() }, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-preview", Kind: kit.FilledButton, Icon: "plan", Label: a.T("planPreview"),
								Disabled: len(parsePlanLines(text.Get())) == 0, OnClick: compute,
							}
						})
					})
					mui.Show(stage.Get, func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-apply", Kind: kit.FilledButton, Icon: "check", Label: a.T("planApply"),
								Disabled: plan.Get().Empty() || a.readOnly(model), OnClick: func() {
									closeDialog()
									a.applyPlan(model, plan.Peek())
								},
							}
						})
					})
				},
			},
		}
	})
}

// planBody shows what the plan would do, in the order that it does it: the plugins, the versions, what is put in effect, the
// variables that change, what may stand in the way, what cannot be done, and the commands that it queues.
func (a *App) planBody(k kit.Ctx, now func() state.Plan) {
	cs := k.Colors()
	line := func(id, text string, color kit.Color) {
		kit.Label(k, text, kit.Type(kit.BodyMedium), color, kit.Breakable(), kit.Selectable()).Key(id).Style(s.Margin(0, gapL, 0, gapL))
	}
	section := func(title string) { kit.GroupHeader(k, func() string { return a.T(title) }, nil) }
	plan := now()
	if len(plan.Plugins) > 0 {
		section("planPlugins")
		for _, one := range plan.Plugins {
			text := a.T("planPluginAdd", "name", one.Name, "source", cmpOr(sourceOf(one.Source), a.T("planRegistry")))
			if one.Added {
				text = a.T("planPluginHave", "name", one.Name)
			}
			line("plugin:"+one.Name, text, cs.OnSurface)
		}
	}
	if len(plan.Versions) > 0 {
		section("planVersions")
		for _, one := range plan.Versions {
			name := one.Sdk + "@" + one.Version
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
				text += " " + a.T("planUsedBy", "projects", strings.Join(names, ", "))
			}
			line("version:"+name, text, cs.OnSurface)
		}
	}
	if len(plan.Uses) > 0 {
		section("planUses")
		for _, one := range plan.Uses {
			where := a.T("planScopeGlobal")
			if one.Scope == core.UseScopeProject {
				where = a.T("planScopeProject", "name", state.ProjectRef{Path: one.Project}.Name())
			}
			switch {
			case one.Same:
				line("use:"+one.Command, a.T("planUseSame", "sdk", one.Sdk, "where", where, "version", one.Version), cs.OnSurfaceVariant)
			default:
				line("use:"+one.Command, a.T("planUseChange", "sdk", one.Sdk, "where", where, "was", dash(one.Was), "now", one.Version), cs.OnSurface)
			}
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
			line("env:"+sdk, a.T("planEnv", "sdk", sdk, "variables", strings.Join(bySdk[sdk], ", ")), cs.OnSurface)
		}
	}
	if len(plan.Conflicts) > 0 {
		section("planConflicts")
		for i, one := range plan.Conflicts {
			key := map[string]string{"shadowed": "planConflictShadowed", "system": "planConflictSystem", "linked": "planConflictLinked"}[one.Kind]
			line("conflict"+itoa(i), a.T(key, "sdk", one.Sdk, "path", one.Path, "version", one.Version), cs.Error)
		}
	}
	if len(plan.Problems) > 0 {
		section("planProblems")
		for i, one := range plan.Problems {
			text := one.Reason
			if one.Unknown {
				text = a.T("planUnknownPlugin", "name", one.Entry.Sdk)
			}
			line("problem"+itoa(i), one.Entry.Sdk+": "+text, cs.Error)
		}
	}
	section("planCommands")
	if plan.Empty() {
		line("none", a.T("planNothing"), cs.OnSurfaceVariant)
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
		a.notify(a.T("environmentReadOnly"))
		return
	}
	run, err := model.ApplyPlan(plan)
	if err != nil {
		a.notify(a.describeError(err))
		return
	}
	a.navigate(destTasks)
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("planQueued", "count", len(run.Tasks)), Action: a.T("actionCancel"), OnAction: func() { run.Cancel(model) },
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
			a.env.ShowSnackbar(kit.Snack{Text: a.T("planDone", "count", done), Action: a.T("actionUndo"), OnAction: func() {
				tasks, err := model.UndoPlan(run)
				switch {
				case err != nil:
					a.mustSee(a.describeError(err))
				case len(tasks) > 0:
					a.navigate(destTasks)
				}
			}})
		})
	}()
}
