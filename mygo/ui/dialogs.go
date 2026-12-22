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

package ui

import (
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// confirmation describes a dialog that asks the user to confirm an action. Its texts are said in the language of the
// window, which they follow.
type confirmation struct {
	Title, Body, ConfirmLabel func() string
	Icon                      string
	// Destructive draws the confirmation in the colour of errors.
	Destructive bool
	OnConfirm   func()
	// OnClose, when set, runs as the dialog closes, whichever way it is answered, before OnConfirm.
	OnClose func()
}

// says is a message of the language of the interface, as a function that a binding follows (App.T).
func (a *App) says(key string, pairs ...any) func() string {
	return func() string { return a.T(key, pairs...) }
}

// confirm asks the user to confirm an action.
func (a *App) confirm(id string, question confirmation) {
	text := func(say func() string) func() string {
		if say == nil {
			return func() string { return "" }
		}
		return say
	}
	a.env.ShowDialog(id, func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon: question.Icon, IconError: question.Destructive, TitleFunc: text(question.Title), OnClose: question.OnClose,
			Content: func() {
				kit.Label(k, text(question.Body), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant, kit.Breakable())
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Label: text(question.ConfirmLabel)(), Danger: question.Destructive,
							OnClick: func() {
								closeDialog()
								question.OnConfirm()
							},
						}
					})
				},
			},
		}
	})
}

// chooseOptions say what the user chooses with the file chooser of the desktop.
type chooseOptions struct {
	Title string
	// Initial is the directory or the file the chooser starts at.
	Initial string
	// Directory chooses directories instead of files.
	Directory bool
	// FilterLabel and Extensions limit the files that are offered.
	FilterLabel string
	Extensions  []string
	// Save asks where to write a file, which Initial names, instead of which to read.
	Save bool
}

// choose lets the user choose a file or a directory, and runs onChosen with it
// on the main thread.
func (a *App) choose(options chooseOptions, onChosen func(path string)) {
	go func() {
		path := a.desktop.choose(options)
		if path == "" {
			return
		}
		a.post(func() { onChosen(path) })
	}()
}

// home is the home folder of the user, which a chooser starts in.
func (a *App) home() string { return core.HomeDirectory(runtime.GOOS, a.environment) }

// browseButton is the button that opens a chooser to fill a field.
func (a *App) browseButton(k kit.Ctx, onClick func()) mui.Element {
	return kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{ID: "browse", Kind: kit.TonalIconButton, Icon: "folder", Tooltip: a.T("actionBrowse"), OnClick: onClick}
	})
}

// looking shows that a folder is being looked for, while shown says so, as in another environment, which takes a while.
func (a *App) looking(k kit.Ctx, shown func() bool) {
	mui.Show(shown, func() {
		kit.LoadingIndicator(k, func() kit.LoadingSpec {
			return kit.LoadingSpec{ID: "looking", Size: 32, Label: a.T("loading")}
		}).Style(s.AlignSelf(s.Center), s.Margin(gapM, 0, 0, 0))
	})
}

// askProjectDirectory asks for the project that a version is used in, and uses it
// there: a directory of the environment that the pages show, which starts at the
// folder of the project of a container.
func (a *App) askProjectDirectory(name, version string) {
	model := a.model()
	initial := ""
	if !model.Local() {
		if connection := model.Vfox.Connection(); connection != nil {
			initial = connection.Directory
		}
	}
	// The project that the plugin was opened from is chosen, and, where there is only one, it.
	projects := model.Projects.List()
	switch from := a.shell.selectedProject.Peek(); {
	case a.shell.origin.Peek() == destProjects && slices.ContainsFunc(projects, func(p state.ProjectRef) bool { return p.Path == from }):
		initial = from
	case len(projects) == 1 && initial == "":
		initial = projects[0].Path
	}
	a.env.ShowDialog("project-directory", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		path, problem := mui.NewSignal(initial), mui.NewSignal("")
		// checking says that the directory of another environment is looked for, and
		// closed that the dialog is gone, so that what is found comes too late.
		checking := mui.NewSignal(false)
		closed := false
		use := func(directory string) {
			closeDialog()
			command, err := model.Cli.Use(name, version, core.UseScopeProject, directory)
			a.runIn(model, command, err)
		}
		submit := func() {
			directory := strings.TrimSpace(path.Peek())
			switch {
			case checking.Peek():
				return
			case directory == "" || model.Local() && !isDirectory(directory):
				problem.Set(a.T("useProjectInvalid"))
				return
			case model.Local():
				use(directory)
				return
			}
			checking.Set(true)
			go func() {
				files, _, err := model.Vfox.Machine()
				found := err == nil && files.IsDir(directory)
				a.post(func() {
					if closed {
						return
					}
					checking.Set(false)
					switch {
					case err != nil:
						problem.Set(a.describeError(err))
					case !found:
						problem.Set(a.T("useProjectInvalid"))
					default:
						use(directory)
					}
				})
			}()
		}
		browse := func() {
			a.choosePath(model, chooseOptions{Title: a.T("useProjectDirectory"), Initial: a.home(), Directory: true},
				func(chosen string) {
					path.Set(chosen)
					problem.Set("")
				},
				func() { problem.Set(a.T("environmentPathHidden", "name", a.modelName(model))) })
		}
		return kit.DialogSpec{
			Icon: "projectScope", TitleFunc: func() string { return a.T("useProjectTitle", "name", name, "version", version) }, MaxWidth: 560,
			OnClose: func() { closed = true },
			Content: func() {
				kit.Label(k, func() string { return a.T("useProjectBody") }, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
				mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.Align(s.Start), s.Margin(gapL, 0, 0, 0)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						helper := ""
						if !model.Local() {
							helper = a.T("environmentPathInside", "name", a.environmentName(a.environmentInfo(model.ID(), a.mirror.env(model).vfox.Get())))
						}
						return kit.TextFieldSpec{
							ID: "path", Label: a.T("useProjectDirectory"), Helper: helper, Error: problem.Get(), AutoFocus: true, Text: path,
							OnSubmit: func(string) { submit() }, OnChange: func(string) { problem.Set("") },
						}
					}).Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return scaled(k, 200) }))
					if canBrowse(model) {
						a.browseButton(k, browse).Style(s.Margin(gapS, 0, 0, 0))
					}
				})
				a.looking(k, checking.Get)
				a.projectChoices(k, model, name, path, func() { problem.Set("") })
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Label: a.T("useProjectConfirm"), Disabled: checking.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}

// projectChoices lists the projects under the folder of a dialog that has one use a version of sdk, to choose one by
// pressing it, with what each uses of the plugin; chosen is called as one is.
func (a *App) projectChoices(k kit.Ctx, model *state.EnvModel, sdk string, path *mui.Signal[string], chosen func()) {
	a.askAboutProjects(model)
	cs := k.Colors()
	mui.Show(func() bool { return len(a.projectViews(model)) > 0 }, func() {
		mui.Column().Style(s.Margin(gapL, 0, 0, 0)).Children(func() {
			kit.GroupHeader(k, func() string { return a.T("useProjectList") }, nil)
			kit.ListGroup(k, func() []kit.ListItemSpec {
				current := strings.TrimSpace(path.Get())
				var rows []kit.ListItemSpec
				for _, view := range a.projectViews(model) {
					folder, said := view.ref.Path, view.ref.Path
					for _, tool := range view.project.Tools {
						if strings.EqualFold(tool.Sdk, sdk) {
							said += "\n" + pageTool(tool).State(a.T)
							break
						}
					}
					rows = append(rows, kit.ListItemSpec{
						ID: "use-in:" + folder, Title: view.ref.Name(), Subtitle: said, SubtitleLines: 4, Wrap: a.itemWraps(),
						Name:     strings.Join(append([]string{view.ref.Name()}, strings.Split(said, "\n")...), ", "),
						Selected: folder == current,
						Trailing: func() {
							mui.Show(func() bool { return strings.TrimSpace(path.Get()) == folder }, func() {
								kit.Icon(k, "succeeded", 24, cs.Primary, 0)
							})
						},
						OnClick: func() {
							path.Set(folder)
							chosen()
						},
					})
				}
				return rows
			}).FocusGroup(mui.Vertical).Label(a.T("useProjectList"))
		})
	})
}

// askCustomPlugin asks for the source of a plugin that is not in the registry, and
// adds it. The dialog stays while vfox adds it, and keeps what was typed where vfox cannot, with why under the source.
func (a *App) askCustomPlugin() {
	a.env.ShowDialog("custom-plugin", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		source, alias := mui.NewSignal(""), mui.NewSignal("")
		sourceProblem, aliasProblem := mui.NewSignal(""), mui.NewSignal("")
		adding := mui.NewSignal(false)
		closed := false
		submit := func() {
			if adding.Peek() {
				return
			}
			from, as := strings.TrimSpace(source.Peek()), strings.TrimSpace(alias.Peek())
			sourceProblem.Set("")
			aliasProblem.Set("")
			if from == "" {
				sourceProblem.Set(a.T("pluginsCustomRequired"))
			}
			if as != "" && !core.IsValidPluginName(as) {
				aliasProblem.Set(a.T("pluginsCustomInvalidName"))
			}
			if sourceProblem.Peek() != "" || aliasProblem.Peek() != "" {
				return
			}
			model := a.model()
			if model.Vfox.Availability() == state.VfoxOutdated {
				sourceProblem.Set(a.T("environmentReadOnly"))
				return
			}
			adding.Set(true)
			// A file of this machine is copied into another environment, which takes a while, as vfox does to add it.
			go func() {
				task, err := model.AddPluginFromSource(from, as)
				if err == nil {
					<-task.Done()
				}
				a.post(func() {
					switch {
					case err != nil && closed:
						a.notify(a.describeError(err))
					case closed:
						// How the task ended is said as of any task.
					case err != nil:
						adding.Set(false)
						sourceProblem.Set(a.describeError(err))
					case task.Status() == state.TaskFailed:
						adding.Set(false)
						message, _ := task.ErrorMessage()
						sourceProblem.Set(message)
					default:
						closeDialog()
					}
				})
			}()
		}
		browse := func() {
			a.choose(chooseOptions{
				Title: a.T("pluginsCustomSource"), Initial: a.home(), FilterLabel: a.T("pluginsCustomFileType"),
				Extensions: []string{"zip", "lua"},
			}, func(chosen string) {
				source.Set(chosen)
				sourceProblem.Set("")
			})
		}
		return kit.DialogSpec{
			OnClose: func() { closed = true },
			Icon:    "plugins", TitleFunc: func() string { return a.T("pluginsCustomTitle") }, MaxWidth: 560,
			Content: func() {
				mui.Row().Style(s.Gap(gapS), s.Align(s.Start)).Children(func() {
					kit.TextField(k, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID: "source", Label: a.T("pluginsCustomSource"), Helper: a.T("pluginsCustomSourceHelp"), Error: sourceProblem.Get(),
							AutoFocus: true, Text: source, OnSubmit: func(string) { submit() },
						}
					}).Style(s.Grow(1), s.Shrink(1))
					a.browseButton(k, browse).Style(s.Margin(gapS, 0, 0, 0))
				})
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "alias", Label: a.T("pluginsCustomAlias"), Helper: a.T("pluginsCustomAliasHelp"), Error: aliasProblem.Get(),
						Text: alias, OnSubmit: func(string) { submit() },
					}
				}).Style(s.Margin(gapL, 0, 0, 0))
				mui.Show(adding.Get, func() {
					mui.Row().Style(s.Gap(gapM), s.Align(s.Center), s.Margin(gapL, 0, 0, 0)).Children(func() {
						kit.LoadingIndicator(k, func() kit.LoadingSpec {
							return kit.LoadingSpec{ID: "adding-from-source", Size: 32, Label: a.T("loading")}
						})
						kit.Label(k, func() string { return a.T("taskAddPluginFromSource") }, kit.Type(kit.BodyMedium),
							k.Colors().OnSurfaceVariant, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Label: a.T("pluginsCustomConfirm"), Disabled: adding.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}
