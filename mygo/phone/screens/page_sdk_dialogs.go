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

// The dialogs of an SDK's page: naming an alias, changing a variable, and the two
// confirmations that the web asks before it uninstalls a version or removes a plugin.

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkCancelAction is the button that closes a dialog without doing anything.
func sdkCancelAction(c kit.Ctx, close func()) func() {
	return func() {
		kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID:      "sdkCancel",
				Kind:    kit.TextButton,
				Label:   tr("actionCancel"),
				OnClick: close,
			}
		})
	}
}

// sdkOpenAlias opens the dialog that names an alias of a version of the plugin. The
// version it names is version when one is given; otherwise it is the version in use,
// or else the first installed one, as the web chooses it.
func (r *Root) sdkOpenAlias(name, version string) {
	if version == "" {
		version = r.sdkDefaultVersion(name)
	}
	r.showDialog(r.env, "sdkAlias/"+name, func(c kit.Ctx, close func()) kit.DialogSpec {
		alias, target := ui.NewSignal(""), ui.NewSignal(version)
		call := newDialogCall()
		call.close = close
		submit := func() {
			a, v := strings.TrimSpace(alias.Peek()), strings.TrimSpace(target.Peek())
			if a == "" || v == "" {
				return
			}
			r.submitTask(call, remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: name, Alias: a, Version: v})
		}
		return kit.DialogSpec{
			Icon:      "alias",
			TitleFunc: msg("phoneAliasTitle"),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(16)).Children(func() {
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:        "sdkAliasName",
							Label:     tr("aliasField"),
							Text:      alias,
							Monospace: true,
							AutoFocus: true,
							Error:     call.problem.Get(),
							OnChange:  func(string) { call.edited() },
							OnSubmit:  func(string) { submit() },
						}
					})
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:        "sdkAliasVersion",
							Label:     tr("linkVersionField"),
							Text:      target,
							Monospace: true,
							OnChange:  func(string) { call.edited() },
							OnSubmit:  func(string) { submit() },
						}
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:       "sdkAliasSave",
							Icon:     "alias",
							Label:    tr("aliasConfirm"),
							Disabled: call.busy.Get(),
							OnClick:  submit,
						}
					})
				},
			},
		}
	})
}

// sdkOpenVariable opens the dialog that sets a variable of the plugin: what the
// variable is for, its key, a field for its address when it is a URL, and the quick
// picks of its presets and of the default. A save that fails is said in the dialog,
// which stays open; a save that works closes it and says so.
func (r *Root) sdkOpenVariable(name string, variable remote.Variable) {
	place := r.service.Place()
	r.showDialog(r.env, "sdkVariable/"+name+"/"+variable.Key, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		value := ui.NewSignal(variable.Value)
		save := newDialogCall()
		save.close = close
		save.ok = func() { c.Env.ShowSnackbar(kit.Snack{Text: once("settingsSaved"), Where: r.onceLeft(place)}) }
		submit := func() {
			key, text := variable.Key, strings.TrimSpace(value.Peek())
			send := func() {
				r.submit(save, func(ctx context.Context) error {
					return r.service.SetVariable(ctx, name, key, text)
				})
			}
			// The question is asked over the dialog, which waits for the answer and keeps
			// what was typed.
			if variable.NeedsConfirmation(text) {
				r.sdkConfirmVariable(c.Env, name, variable, text, send)
				return
			}
			send()
		}
		return kit.DialogSpec{
			Icon:      "options",
			TitleFunc: func() string { return variable.Label.In(sdkChinese()) },
			OnClose:   save.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					if variable.Help.In(false) != "" || variable.Help.In(true) != "" {
						kit.Label(c, func() string { return variable.Help.In(sdkChinese()) }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
					}
					kit.Label(c, variable.Key, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace())
					if variable.Kind == remote.VariableURL || variable.Kind == remote.VariableText {
						label := "variableAddress"
						if variable.Kind == remote.VariableText {
							label = "variableValue"
						}
						kit.TextField(c, func() kit.TextFieldSpec {
							return kit.TextFieldSpec{
								ID:        "sdkVariableValue",
								Label:     tr(label),
								Hint:      variable.Example,
								Text:      value,
								Monospace: true,
								Error:     save.problem.Get(),
								OnChange:  func(string) { save.edited() },
								OnSubmit:  func(string) { submit() },
							}
						})
					} else {
						ui.Show(func() bool { return save.problem.Get() != "" }, func() {
							kit.Label(c, save.problem, kit.Type(kit.BodyMedium), cs.Error)
						})
					}
					kit.Label(c, msg("variablePresets"), kit.Type(kit.TitleSmall), cs.OnSurfaceVariant)
					ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(8)).Children(func() {
						pick := func(id string, label func() string, to string) {
							kit.FilterChip(c, func() kit.ChipSpec {
								return kit.ChipSpec{
									ID:       id,
									Label:    label(),
									Selected: strings.TrimSpace(value.Get()) == to,
									OnClick: func() {
										value.Set(to)
										save.edited()
									},
								}
							})
						}
						pick("sdkDefaultValue", msg("variableDefaultOption"), "")
						for _, preset := range variable.Presets {
							pick("sdkPreset/"+preset.Value, func() string { return preset.Name.In(sdkChinese()) }, preset.Value)
						}
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:       "sdkVariableSave",
							Label:    tr("actionSave"),
							Disabled: save.busy.Get(),
							OnClick:  submit,
						}
					})
				},
			},
		}
	})
}

// sdkChangeVariable sets a variable of the plugin name to value, after a
// question for a value from a profile that the application of the computer did
// not ship. It is for a switch, which has no dialog that waits for the answer.
func (r *Root) sdkChangeVariable(env *kit.Env, name string, variable remote.Variable, value string) {
	place := r.service.Place()
	set := func() {
		r.Do(func(ctx context.Context) error {
			err := r.service.SetVariable(ctx, name, variable.Key, value)
			if err == nil {
				r.confirm(place, once("settingsSaved"))
			}
			return r.sayRefusal(err)
		}, "")
	}
	if !variable.NeedsConfirmation(value) {
		set()
		return
	}
	r.sdkConfirmVariable(env, name, variable, value, set)
}

// sdkConfirmVariable asks before a variable of the plugin name is set to a value from
// a profile that the application of the computer did not ship, and then runs set.
func (r *Root) sdkConfirmVariable(env *kit.Env, name string, variable remote.Variable, value string, set func()) {
	r.confirmDialog(env, "sdkVariableConfirm/"+name+"/"+variable.Key, "warning",
		msg("variableConfirmTitle"), msg("variableConfirmBody", "key", variable.Key, "value", value), msg("variableConfirmAction"), false, set)
}

// sdkConfirmReinstall asks before a version of the plugin name is installed again: vfox removes the copy that is there first, so a
// download that fails leaves no version at all.
func (r *Root) sdkConfirmReinstall(name, version string) {
	subject := name + "@" + version
	r.confirmDialog(r.env, "sdkReinstall/"+subject, "refresh",
		msg("findingReinstallTitle", "name", subject), msg("findingReinstallBody"), msg("versionReinstall"), true, func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version, Reinstall: true})
		})
}

// sdkConfirmUninstall asks before a version of the plugin name is uninstalled, and
// then queues it. The question names the plugin and the version, and says what it
// means for the version in use, which the inventory tells, and which projects use it.
func (r *Root) sdkConfirmUninstall(name, version string) {
	r.sdkConfirmDelete("sdkUninstall/"+name+"/"+version, "uninstall", msg("versionUninstall"), name+"@"+version,
		func(inventory app.Resource[remote.Inventory]) string {
			return sdkUninstallBody(inventory, name, version)
		}, func(projects remote.Projects) []string { return projectsUsing(projects, name, version) }, func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestUninstall, Sdk: name, Version: version})
		})
}

// sdkUninstallBody says what uninstalling a version of the plugin name deletes: its
// files, and for the version in use, that vfox switches to another.
func sdkUninstallBody(res app.Resource[remote.Inventory], name, version string) string {
	inventory, _ := res.Value()
	if sdk, ok := sdkFindInstalled(inventory.Installed.Value, name); ok && sdk.HasCurrent && sdk.Current == version {
		return tr("versionUninstallCurrentBody")
	}
	return tr("versionUninstallBody")
}

// sdkConfirmRemove asks before the plugin is removed, with every version that it
// installed, which the question counts, and the projects that use one, and then queues
// the removal. The page of the plugin closes with it, since the plugin goes away.
func (r *Root) sdkConfirmRemove(name string) {
	r.sdkConfirmDelete("sdkRemove/"+name, "removePlugin", msg("sdkRemoveConfirm"), name,
		func(inventory app.Resource[remote.Inventory]) string { return sdkRemoveBody(inventory, name) },
		func(projects remote.Projects) []string { return projectsUsing(projects, name, "") }, func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestRemove, Sdk: name})
			if top, ok := r.app.Top(); ok && top.Kind == app.PageSDK && top.Name == name {
				r.app.Pop()
			}
		})
}

// sdkConfirmDelete asks before something of a plugin is deleted: the dialog is titled
// with what it does, names what it does it to, which is a name that breaks where the
// room is short, and says what is lost, as body says it of the inventory, and which of
// the projects use it, as uses names them, both of which it follows. ok runs once the
// person agrees.
func (r *Root) sdkConfirmDelete(id, icon string, label func() string, subject string, body func(app.Resource[remote.Inventory]) string,
	uses func(remote.Projects) []string, ok func(),
) {
	r.showDialog(r.env, id, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		inventory := r.src.inventory.use(c, one{})
		projects := r.src.projects.use(c, one{})
		return kit.DialogSpec{
			Icon:      icon,
			IconError: true,
			TitleFunc: label,
			Content: func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					kit.Label(c, subject, kit.Type(kit.BodyLarge), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Centered())
					kit.Label(c, func() string {
						listed, _ := projects.Get().Value()
						return usedBy(body(inventory.Get()), uses(listed))
					}, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable(), kit.Centered())
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:     "sdkDeleteConfirm",
							Label:  label(),
							Danger: true,
							OnClick: func() {
								close()
								ok()
							},
						}
					})
				},
			},
		}
	})
}

// sdkRemoveBody says what removing the plugin name deletes, with the number of its
// installed versions, once the inventory tells it.
func sdkRemoveBody(res app.Resource[remote.Inventory], name string) string {
	inventory, loaded := res.Value()
	if !loaded || len(inventory.Installed.Value) == 0 && (inventory.Installed.Loading || inventory.Installed.Error != "") {
		return tr("phoneSdkRemoveBodyUnread")
	}
	sdk, _ := sdkFindInstalled(inventory.Installed.Value, name)
	return tr("sdkRemoveBody", "count", len(sdk.Versions))
}
