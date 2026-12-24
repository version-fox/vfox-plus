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

package screens

// The plan: a preview of what a set of plugins and versions would do, which the computer works out and runs nothing of, and
// the button that has it queue the plan as one run that is cancelled and undone as a whole (docs/en/dev/ui-spec.md#plan-a-preview;
// the desktop's mygo/ui/plan.go does the same). The registry opens it with the plugins that are picked in it, and the
// command palette with none.

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// planActionsGap is the gap between the buttons of the dialog of the plan, which the kit's dialog puts 8 dp apart: the width that a
// step needs is measured with it (pages.StepRoom).
const planActionsGap = 8

// The values of the choice of where the versions of a plan are used.
const (
	planUseNowhere = "none"
	planUseGlobal  = "global"
	planUseProject = "project:"
)

// planPoll is how often the phone asks whether the tasks of an applied plan have ended, and planWatchFor how long it asks.
var (
	planPoll     = 2 * time.Second
	planWatchFor = 30 * time.Minute
)

// parsePlanLines reads the entries of the field of the plan: a plugin on each line, or several on one, separated by spaces or
// commas, each `plugin` or `plugin@version`; blank lines and those that start with # are left out.
func parsePlanLines(text string) []remote.PlanEntry {
	var entries []remote.PlanEntry
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, word := range strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\r' }) {
			sdk, version, _ := strings.Cut(word, "@")
			if sdk != "" {
				entries = append(entries, remote.PlanEntry{Sdk: sdk, Version: version})
			}
		}
	}
	return entries
}

// planScoped is the entries with where their versions are used, as choice says: a plugin without a version is not used.
func planScoped(entries []remote.PlanEntry, choice string) []remote.PlanEntry {
	scoped := slices.Clone(entries)
	for i := range scoped {
		switch {
		case scoped[i].Version == "":
		case choice == planUseGlobal:
			scoped[i].Scope = remote.PlanScopeGlobal
		case strings.HasPrefix(choice, planUseProject):
			scoped[i].Scope, scoped[i].Project = remote.PlanScopeProject, strings.TrimPrefix(choice, planUseProject)
		}
	}
	return scoped
}

// planProjectName is the name of the folder of a project.
func planProjectName(path string) string {
	path = strings.TrimRight(path, `/\`)
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// planPickToggle picks the plugin for the plan, or lets it go.
func planPickToggle(picked *ui.Signal[string], name string) {
	names := strings.Fields(picked.Peek())
	if i := slices.Index(names, name); i >= 0 {
		names = slices.Delete(names, i, i+1)
	} else {
		names = append(names, name)
	}
	picked.Set(strings.Join(names, " "))
}

// openPlan asks which plugins and versions to preview, and shows what applying them would do. names are the plugins that are in
// the field to begin with.
func (r *Root) openPlan(names []string) {
	place := r.service.Place()
	r.showDialog(r.env, "plan", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		text := ui.NewSignal(strings.Join(names, "\n"))
		scope := ui.NewSignal(planUseNowhere)
		stage := ui.NewSignal(false)
		plan := ui.NewStore(remote.Plan{})
		asked := ui.NewStore([]remote.PlanEntry(nil))
		call := newDialogCall()
		readOnly := r.readOnly(k)
		compute := func() {
			entries := planScoped(parsePlanLines(text.Peek()), scope.Peek())
			if len(entries) == 0 {
				return
			}
			if !call.begin() {
				return
			}
			r.Do(func(ctx context.Context) error {
				previewed, err := r.service.PreviewPlanAt(ctx, place, entries)
				r.later(func() {
					if said, _ := call.end(err); said != "" {
						r.env.ShowSnackbar(kit.Snack{Text: said})
					}
					if err == nil {
						plan.Set(previewed)
						asked.Set(entries)
						stage.Set(true)
					}
				})
				return dismissing(err)
			}, "")
		}
		choices := func() []kit.Choice {
			list := []kit.Choice{{Value: planUseNowhere, Label: tr("planUseNowhere")}, {Value: planUseGlobal, Label: tr("planUseGlobal")}}
			projects, _ := r.service.Projects().Value()
			for _, project := range projects.Projects {
				list = append(list, kit.Choice{Value: planUseProject + project.Path, Label: tr("planUseProject", "name", project.Name)})
			}
			return list
		}
		edit := func() {
			ui.Column().Style(s.Gap(12), s.Align(s.Stretch)).Children(func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "plan-text", Label: tr("planEntries"), Hint: "nodejs@22\njava@21", AutoFocus: true, Text: text, Lines: 4, MaxLines: 10, Monospace: true,
						Error:    call.problem.Get(),
						OnChange: func(string) { call.edited() },
					}
				})
				kit.Dropdown(k, func() kit.DropdownSpec {
					return kit.DropdownSpec{ID: "plan-scope", Value: scope.Get(), Choices: choices(), OnSelect: scope.Set, Width: kit.DialogContentWidth(k, 560)}
				})
			})
		}
		preview := func() {
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() { r.planBody(k, plan.Peek()) })
			})
		}
		// The buttons of the steps, which the width that the dialog needs for a step is measured from (pages.StepRoom).
		var cancelButton, backButton, previewButton, applyButton ui.Element
		buttonsWidth := func() float32 {
			if stage.Peek() {
				return pages.RowWidth(planActionsGap, cancelButton, backButton, applyButton)
			}
			return pages.RowWidth(planActionsGap, cancelButton, previewButton)
		}
		return kit.DialogSpec{
			Icon: "plan", TitleFunc: msg("planTitle"), Tall: true,
			OnClose: call.leave,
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
				pages.StepRoom(k, stage.Get, func() float32 { return kit.DialogContentWidth(k, 0) }, buttonsWidth, func() ui.Element {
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
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					ui.Show(stage.Get, func() {
						backButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "plan-back", Kind: kit.TextButton, Icon: "back", Label: tr("actionBack"), OnClick: func() { stage.Set(false) }}
						}).Style(pages.Crossfade(k))
					})
				},
				func() {
					ui.Show(func() bool { return !stage.Get() }, func() {
						previewButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-preview", Kind: kit.FilledButton, Icon: "plan", Label: tr("planPreview"),
								Disabled: len(parsePlanLines(text.Get())) == 0 || call.busy.Get(), OnClick: compute,
							}
						}).Style(pages.Crossfade(k))
					})
					ui.Show(stage.Get, func() {
						applyButton = kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "plan-apply", Kind: kit.FilledButton, Icon: "check", Label: tr("planApply"),
								Disabled: plan.Get().Empty() || readOnly(), OnClick: func() {
									closeDialog()
									r.applyPlan(place, asked.Peek())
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
// variables that change, what may stand in the way, what cannot be done, and the commands that it queues. The plan is the one that
// was worked out, which does not change while it is shown; what is said of it follows the language.
func (r *Root) planBody(k kit.Ctx, plan remote.Plan) {
	cs := k.Colors()
	line := func(id string, text func() string, color kit.Color) {
		kit.Label(k, text, kit.Type(kit.BodyMedium), color, kit.Breakable(), kit.Selectable()).Key(id).Style(s.Margin(0, 16, 0, 16))
	}
	section := func(title string) { kit.GroupHeader(k, msg(title), nil) }
	if len(plan.Plugins) > 0 {
		section("planPlugins")
		for _, one := range plan.Plugins {
			line("plugin:"+one.Name, func() string {
				if one.Added {
					return tr("planPluginHave", "name", one.Name)
				}
				source := pluginShortSource(one.Source)
				if source == "" {
					source = tr("planRegistry")
				}
				return tr("planPluginAdd", "name", one.Name, "source", source)
			}, cs.OnSurface)
		}
	}
	if len(plan.Versions) > 0 {
		section("planVersions")
		for _, one := range plan.Versions {
			name := one.Sdk + "@" + one.Version
			line("version:"+name, func() string {
				text := tr("planVersionInstall", "name", name)
				switch {
				case one.Alias != "":
					text = tr("planVersionAlias", "name", name, "version", one.Alias)
				case one.Installed:
					text = tr("planVersionHave", "name", name)
				}
				if len(one.UsedBy) > 0 {
					names := make([]string, len(one.UsedBy))
					for i, path := range one.UsedBy {
						names[i] = planProjectName(path)
					}
					text += " " + tr("planUsedBy", "projects", strings.Join(names, ", "))
				}
				return text
			}, cs.OnSurface)
		}
	}
	if len(plan.Uses) > 0 {
		section("planUses")
		for i, one := range plan.Uses {
			color := cs.OnSurface
			if one.Same {
				color = cs.OnSurfaceVariant
			}
			line("use"+strconv.Itoa(i), func() string {
				where := tr("planScopeGlobal")
				if one.Scope == remote.PlanScopeProject {
					where = tr("planScopeProject", "name", planProjectName(one.Project))
				}
				if one.Same {
					return tr("planUseSame", "sdk", one.Sdk, "where", where, "version", one.Version)
				}
				was := one.Was
				if was == "" {
					was = "–"
				}
				return tr("planUseChange", "sdk", one.Sdk, "where", where, "was", was, "now", one.Version)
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
			line("env:"+sdk, func() string { return tr("planEnv", "sdk", sdk, "variables", strings.Join(bySdk[sdk], ", ")) }, cs.OnSurface)
		}
	}
	if len(plan.Conflicts) > 0 {
		section("planConflicts")
		keys := map[string]string{remote.PlanConflictShadowed: "planConflictShadowed", remote.PlanConflictSystem: "planConflictSystem", remote.PlanConflictLinked: "planConflictLinked"}
		for i, one := range plan.Conflicts {
			key := keys[one.Kind]
			if key == "" {
				continue
			}
			line("conflict"+strconv.Itoa(i), func() string { return tr(key, "sdk", one.Sdk, "path", one.Path, "version", one.Version) }, cs.Error)
		}
	}
	if len(plan.Problems) > 0 {
		section("planProblems")
		for i, one := range plan.Problems {
			line("problem"+strconv.Itoa(i), func() string {
				if one.Unknown {
					return one.Entry.Sdk + ": " + tr("planUnknownPlugin")
				}
				return one.Entry.Sdk + ": " + one.Reason
			}, cs.Error)
		}
	}
	section("planCommands")
	if plan.Empty() {
		line("none", msg("planNothing"), cs.OnSurfaceVariant)
		return
	}
	for i, command := range plan.Commands {
		kit.Card(k, kit.CardSpec{
			ID: "command" + strconv.Itoa(i), Color: cs.SurfaceContainerLowest, Radius: kit.CornerMedium,
			Children: func() {
				kit.Label(k, command.Line, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Selectable(), kit.Monospace(), kit.Breakable()).
					Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(8, 12))
			},
		}).Style(s.MinWidth(0))
	}
}

// applyPlan has the computer of place queue the plan of the entries as one run, and says so with the button that cancels what has
// not run; once the tasks have ended, what they did, with the button that takes it back.
func (r *Root) applyPlan(place app.Place, entries []remote.PlanEntry) {
	r.Do(func(ctx context.Context) error {
		run, err := r.service.ApplyPlanAt(ctx, place, entries)
		if err != nil {
			return r.sayRefusal(err)
		}
		r.later(func() {
			r.app.Push(app.Page{Kind: app.PageTasks})
			r.env.ShowSnackbar(kit.Snack{
				Text: once("planQueued", "count", len(run.Tasks)), Action: once("actionCancel"), Group: undoGroup(place, "plan", run.ID),
				OnAction: func() {
					r.Do(func(ctx context.Context) error { return r.sayRefusal(r.service.CancelPlanAt(ctx, place, run.ID)) }, "")
				},
			})
		})
		return r.watchPlan(ctx, place, run)
	}, "")
}

// watchPlan waits for the tasks of the run to end, and says how many succeeded, with the Undo that takes them back. A phone that
// shows another place meanwhile, or whose connection ends, stops asking.
func (r *Root) watchPlan(ctx context.Context, place app.Place, run remote.PlanRun) error {
	ids := make([]int, len(run.Tasks))
	for i, task := range run.Tasks {
		ids[i] = task.ID
	}
	for waited := time.Duration(0); waited < planWatchFor; waited += planPoll {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(planPoll):
		}
		tasks, err := r.service.TasksAt(ctx, place)
		if err != nil {
			return nil
		}
		done, active := 0, false
		for _, task := range tasks {
			if !slices.Contains(ids, task.ID) {
				continue
			}
			switch {
			case taskActive(task.Status):
				active = true
			case task.Status == remote.TaskSucceeded:
				done++
			}
		}
		if active {
			continue
		}
		if done > 0 {
			r.later(func() {
				r.env.ShowSnackbar(kit.Snack{
					Text: once("planDone", "count", done), Action: once("actionUndo"), Group: undoGroup(place, "plan", run.ID),
					OnAction: func() { r.undoPlan(place, run.ID) },
				})
			})
		}
		return nil
	}
	return nil
}

// undoPlan has the computer queue what takes back what the plan did, and says where there was nothing left to take back.
func (r *Root) undoPlan(place app.Place, id string) {
	r.Do(func(ctx context.Context) error {
		tasks, err := r.service.UndoPlanAt(ctx, place, id)
		if err != nil {
			return r.sayRefusal(err)
		}
		r.later(func() {
			if len(tasks) == 0 {
				r.env.ShowSnackbar(kit.Snack{Text: once("undoNothingToRestore"), Keep: true})
				return
			}
			r.app.Push(app.Page{Kind: app.PageTasks})
		})
		return nil
	}, "")
}
