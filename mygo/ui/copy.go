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

// A copy of a version (`vfox install --as`, docs/en/dev/ui-spec.md#toolchain): the same version installed again under a
// name of its own, by which it is then used, aliased and uninstalled.

package ui

import (
	"errors"
	"slices"
	"strings"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// copyNameProblem says why name cannot name a copy of a version of the plugin, as far as the application knows without
// asking vfox, which the field says as it is typed; empty where nothing says so, as for an empty field. The aliases of the
// plugin are those that are read.
func (a *App) copyNameProblem(model *state.EnvModel, sdk, name string, aliases []vfox.VersionAlias) string {
	if name == "" {
		return ""
	}
	problem := func(why state.LinkProblem, target string) string {
		return a.linkProblem(&state.LinkNameError{Sdk: sdk, Name: name, Problem: why, Target: target})
	}
	if !vfox.IsValidCopyName(name) {
		if vfox.IsValidLinkName(name) {
			return problem(state.LinkNameNumber, "")
		}
		return problem(state.LinkNameInvalid, "")
	}
	for _, alias := range aliases {
		if strings.EqualFold(alias.Sdk, sdk) && alias.Alias == name {
			_, version, _ := strings.Cut(alias.Target, "@")
			return problem(state.LinkNameAlias, version)
		}
	}
	for _, installed := range a.mirror.env(model).installed.Peek().Value {
		if installed.Name == sdk && slices.Contains(installed.Versions, name) {
			return problem(state.LinkNameInstalled, "")
		}
	}
	return ""
}

// installCopy checks the name of the copy with vfox and queues its installation, in the background; done takes, on the
// main thread, why it could not, nil where it was queued.
func (a *App) installCopy(model *state.EnvModel, sdk, version, name string, use bool, done func(problem string)) {
	if model.Vfox.Availability() == state.VfoxOutdated {
		done(a.T("environmentReadOnly"))
		return
	}
	go func() {
		_, err := model.InstallCopy(sdk, version, name, use)
		a.post(func() {
			var linkProblem *state.LinkNameError
			switch {
			case errors.As(err, &linkProblem):
				done(a.linkProblem(linkProblem))
			case err != nil:
				done(a.describeError(err))
			default:
				done("")
			}
		})
	}()
}

// askInstallCopy asks for the name of a copy of the installed version of the plugin, with a name that no version has,
// and whether to use it once installed, and installs it.
func (a *App) askInstallCopy(d *detailState, version string) {
	model, sdk := d.model, d.name
	a.env.ShowDialog("install-copy", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		name := mui.NewSignal(model.CopyName(sdk, version))
		problem := mui.NewSignal("")
		use := mui.NewSignal(false)
		checking := mui.NewSignal(false)
		closed := false
		aliases := func() []vfox.VersionAlias { return d.view.Peek().Aliases.Value }
		check := func() string { return a.copyNameProblem(model, sdk, strings.TrimSpace(name.Peek()), aliases()) }
		submit := func() {
			if checking.Peek() {
				return
			}
			chosen := strings.TrimSpace(name.Peek())
			if chosen == "" {
				problem.Set(a.T("copyNameRequired"))
				return
			}
			if found := check(); found != "" {
				problem.Set(found)
				return
			}
			checking.Set(true)
			a.installCopy(model, sdk, version, chosen, use.Peek(), func(found string) {
				if closed {
					return
				}
				checking.Set(false)
				if found != "" {
					problem.Set(found)
					return
				}
				closeDialog()
				a.navigate(destTasks)
			})
		}
		return kit.DialogSpec{
			OnClose: func() { closed = true },
			Icon:    "copyVersion", TitleFunc: func() string { return a.T("copyTitle", "name", sdk, "version", version) }, MaxWidth: 560,
			Content: func() {
				kit.Label(k, func() string { return a.T("copyBody") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "name", Label: a.T("copyNameLabel"), Helper: a.T("copyNameHelp"), Error: problem.Get(),
						AutoFocus: true, Text: name, Monospace: true, OnSubmit: func(string) { submit() },
						// What is typed is checked as it is typed.
						OnChange: func(string) { problem.Set(check()) },
					}
				})
				a.switchRow(k, "copy-use", func() string { return a.T("copyUseGlobally") }, use.Get, func(on bool) { use.Set(on) })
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
							ID: "confirm", Kind: kit.FilledButton, Icon: "copyVersion", Label: a.T("copyInstall"),
							Disabled: checking.Get(), OnClick: submit,
						}
					})
				},
			},
		}
	})
}
