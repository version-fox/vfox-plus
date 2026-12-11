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
						problem.Set(describeError(err))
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

// askCustomPlugin asks for the source of a plugin that is not in the registry, and
// adds it.
func (a *App) askCustomPlugin() {
	a.env.ShowDialog("custom-plugin", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		source, alias := mui.NewSignal(""), mui.NewSignal("")
		sourceProblem, aliasProblem := mui.NewSignal(""), mui.NewSignal("")
		submit := func() {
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
			closeDialog()
			model := a.model()
			if model.Vfox.Availability() == state.VfoxOutdated {
				a.notify(a.T("environmentReadOnly"))
				return
			}
			// A file of this machine is copied into another environment, which takes
			// a while.
			go func() {
				if _, err := model.AddPluginFromSource(from, as); err != nil {
					a.post(func() { a.notify(describeError(err)) })
				}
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
			Icon: "plugins", TitleFunc: func() string { return a.T("pluginsCustomTitle") }, MaxWidth: 560,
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
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: a.T("pluginsCustomConfirm"), OnClick: submit}
					})
				},
			},
		}
	})
}
