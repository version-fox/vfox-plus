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

// The dialogs of the projects: adding one of the folders that the computer suggests,
// removing a project from the list, and adding a tool to a project.

import (
	"context"
	"reflect"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// suggestions lists the folders that the computer suggests to add, which folders gives,
// each with the button that adds it, after which added runs.
func (r *Root) suggestions(k kit.Ctx, folders func() []string, added func()) {
	rows := r.projectRows(k)
	rows.List(func() []kit.ListItemSpec {
		all := folders()
		items := make([]kit.ListItemSpec, 0, len(all))
		for _, folder := range all {
			items = append(items, kit.ListItemSpec{
				ID:       folder,
				Name:     folder,
				Leading:  func(func() kit.Color) { rows.Tile(folder, pages.TileSpec{Name: folderName(folder), Size: 40}) },
				Title:    folderName(folder),
				Subtitle: folder,
				Trailing: func() {
					// The project that is added drops into the list from the button that added it, which goes with its row.
					var add ui.Element
					add = kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "add", Kind: kit.TonalButton, Label: tr("projectsAddSuggestion"),
							OnClick: func() {
								projectDrops.From(folder, add)
								r.Do(func(ctx context.Context) error {
									return r.sayRefusal(r.service.AddProject(ctx, folder))
								}, "")
								added()
							},
						}
					})
				},
			})
		}
		return items
	})
}

// openAddProject opens the dialog that adds a project. A phone adds only the folders
// that the computer suggests, which are those of its development containers; the
// others are added on the computer.
func (r *Root) openAddProject() {
	r.showDialog(r.env, "addProject", func(c kit.Ctx, close func()) kit.DialogSpec {
		res := r.src.projects.use(c, one{})
		suggestions := func() []string {
			list, _ := res.Get().Value()
			return list.Suggestions
		}
		return kit.DialogSpec{
			Icon:      "addProject",
			TitleFunc: msg("projectsAddTitle"),
			Content: func() {
				ui.Show(func() bool { return len(suggestions()) == 0 }, func() {
					kit.Label(c, msg("phoneAddProjectNone"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant,
						kit.Breakable(), kit.Centered())
				}, func() {
					// The list takes the width of the dialog, which otherwise fits its
					// widest row.
					ui.ScrollView().Style(s.Width(func() float32 { return kit.DialogContentWidth(c, 0) }), s.MaxHeight(360)).Children(func() {
						ui.Column().Children(func() {
							r.suggestions(c, suggestions, close)
						})
					})
				})
			},
			Actions: []func(){func() {
				kit.Button(c, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
				})
			}},
		}
	})
}

// removeProject forgets a project that was added, whose files stay, and closes its page. It asks nothing: a snack bar says that the project was
// removed, with the button that puts it back (the computer remembers the project for a while, and adds it again in the environment of the
// removal, whichever the phone shows by then: see Service.AddProjectAt).
func (r *Root) removeProject(path string) {
	// The project comes back by an undo and rises from below: it leaves no button that added it before.
	projectDrops.Forget(path)
	place := r.service.Place()
	name := folderName(path)
	r.Do(func(ctx context.Context) error {
		err := r.service.RemoveProjectAt(ctx, place, path)
		if err != nil && !app.Unsaved(err) {
			return err
		}
		// The computer forgot the project also where it could not save that, which is said: it can be put back all the same.
		r.later(func() {
			r.offer(place, kit.Snack{
				Text: once("projectsRemoved", "name", name), Action: once("actionUndo"), Group: undoGroup(place, "project", path),
				OnAction: func() {
					subject := r.subjectAt(place, name)
					r.service.DoUndo(func(ctx context.Context) error {
						return r.sayRefusalOf(subject, r.service.AddProjectAt(ctx, place, path))
					})
				},
			})
		})
		return err
	}, "")
	if top, ok := r.app.Top(); ok && top.Kind == app.PageProject && top.Name == path {
		r.app.Pop()
	}
}

// addToolForm is what the dialog that adds a tool keeps while it is open: the plugin
// and the version that it has chosen.
type addToolForm struct {
	sdk     *ui.Signal[string]
	version *ui.Signal[string]
}

// settle chooses the plugin and the version of the form among the installed ones,
// where it has none, or one that is not installed any more: the first plugin that the
// project does not name yet, and its version in use, or else its first version.
func (f *addToolForm) settle(installed []remote.InstalledSdk, project remote.Project) {
	sdk, ok := sdkFindInstalled(installed, f.sdk.Peek())
	if !ok {
		sdk = installed[0]
		for _, candidate := range installed {
			named := slices.ContainsFunc(project.Tools, func(t remote.ProjectTool) bool { return t.Sdk == candidate.Name })
			if !named {
				sdk = candidate
				break
			}
		}
		f.sdk.Set(sdk.Name)
	}
	if !slices.Contains(sdk.Versions, f.version.Peek()) {
		version := sdk.Versions[0]
		if sdk.HasCurrent && slices.Contains(sdk.Versions, sdk.Current) {
			version = sdk.Current
		}
		f.version.Set(version)
	}
}

// addToolChoices are what the dialog that adds a tool chooses among: the plugins that
// have a version installed, and the project.
type addToolChoices struct {
	loaded    bool
	installed []remote.InstalledSdk
	project   remote.Project
}

// openAddTool opens the dialog that adds a tool to the project in path: the use of
// one of the installed versions of a plugin in the project.
func (r *Root) openAddTool(path string) {
	r.showDialog(r.env, "addTool/"+path, func(c kit.Ctx, close func()) kit.DialogSpec {
		form := &addToolForm{sdk: ui.NewSignal(""), version: ui.NewSignal("")}
		call := newDialogCall()
		call.close = close
		inventory := r.src.inventory.use(c, one{})
		projects := r.src.projects.use(c, one{})
		choices := ui.NewMemoFunc(func() addToolChoices {
			inv, loaded := inventory.Get().Value()
			list, _ := projects.Get().Value()
			project, _ := list.Find(path)
			var installed []remote.InstalledSdk
			for _, sdk := range inv.Installed.Value {
				if len(sdk.Versions) > 0 {
					installed = append(installed, sdk)
				}
			}
			return addToolChoices{loaded: loaded, installed: installed, project: project}
		}, func(a, b addToolChoices) bool { return reflect.DeepEqual(a, b) })
		// The form chooses among what is installed, as it changes.
		ui.WatchFunc(choices.Get, func(now, _ addToolChoices) {
			if len(now.installed) > 0 {
				form.settle(now.installed, now.project)
			}
		}, func(a, b addToolChoices) bool { return reflect.DeepEqual(a, b) })
		const (
			waiting = iota
			none
			ready
		)
		state := func() int {
			switch now := choices.Get(); {
			case !now.loaded:
				return waiting
			case len(now.installed) == 0:
				return none
			}
			return ready
		}
		return kit.DialogSpec{
			Icon:      "add",
			TitleFunc: msg("projectsAddTool"),
			OnClose:   call.leave,
			Content: func() {
				ui.Show(func() bool { return call.problem.Get() != "" }, func() {
					kit.Label(c, call.problem, kit.Type(kit.BodyMedium), c.Colors().Error, kit.Breakable()).Style(s.Margin(0, 0, 16, 0))
				})
				ui.DynamicOn(state, func(state int) {
					switch state {
					case waiting:
						kit.Label(c, msg("loading"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Centered())
					case none:
						kit.Label(c, msg("projectsAddToolEmpty"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant,
							kit.Breakable(), kit.Centered())
					default:
						addToolFields(c, form, func() []remote.InstalledSdk { return choices.Get().installed }, call.edited)
					}
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "addToolConfirm", Kind: kit.FilledButton, Label: tr("projectsAddTool"),
							Disabled: len(choices.Get().installed) == 0 || call.busy.Get(),
							OnClick: func() {
								r.submitTask(call, useInProjectRequest(path, form.sdk.Peek(), form.version.Peek()))
							},
						}
					})
				},
			},
		}
	})
}

// addToolFields are the choices of the dialog that adds a tool: the plugin, and the
// version of it, among those that installed gives. changed runs as either is chosen.
func addToolFields(c kit.Ctx, form *addToolForm, installed func() []remote.InstalledSdk, changed func()) {
	width := func() float32 { return kit.DialogContentWidth(c, 0) }
	plugins := func() []kit.Choice {
		var plugins []kit.Choice
		for _, sdk := range installed() {
			plugins = append(plugins, kit.Choice{Value: sdk.Name, Label: sdk.Name})
		}
		return plugins
	}
	versions := func() []kit.Choice {
		var versions []kit.Choice
		if sdk, ok := sdkFindInstalled(installed(), form.sdk.Get()); ok {
			for _, version := range sdk.Versions {
				versions = append(versions, kit.Choice{Value: version, Label: version})
			}
		}
		return versions
	}
	field := func(id string, label func() string, value *ui.Signal[string], choices func() []kit.Choice, choose func(string)) {
		ui.Column().Key(id).Style(s.Gap(4)).Children(func() {
			kit.Label(c, label, kit.Type(kit.LabelLarge), c.Colors().OnSurfaceVariant)
			kit.Dropdown(c, func() kit.DropdownSpec {
				return kit.DropdownSpec{ID: id, Value: value.Get(), Choices: choices(), OnSelect: choose, Width: width()}
			})
		})
	}
	ui.Column().Style(s.Width(width), s.Gap(16)).Children(func() {
		field("toolPlugin", msg("projectsAddToolPlugin"), form.sdk, plugins, func(sdk string) {
			form.sdk.Set(sdk)
			form.version.Set("")
			if now := installed(); len(now) > 0 {
				form.settle(now, remote.Project{})
			}
			changed()
		})
		field("toolVersion", msg("projectsAddToolVersion"), form.version, versions, func(version string) {
			form.version.Set(version)
			changed()
		})
	})
}
