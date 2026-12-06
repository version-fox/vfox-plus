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

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkCancelAction is the button that closes a dialog without doing anything.
func sdkCancelAction(c kit.Ctx, close func()) func() {
	return func() {
		kit.Button(c, kit.ButtonSpec{
			ID:      "sdkCancel",
			Kind:    kit.TextButton,
			Label:   i18n.Text("cancel"),
			OnClick: close,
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
	alias, target := "", version
	call := &dialogCall{}
	r.showDialog(r.env, "sdkAlias/"+name, func(c kit.Ctx, close func()) kit.DialogSpec {
		state := call.poll()
		if state.done || state.dismissed {
			close()
		}
		submit := func() {
			a, v := strings.TrimSpace(alias), strings.TrimSpace(target)
			if a == "" || v == "" {
				return
			}
			r.submitTask(call, remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: name, Alias: a, Version: v})
		}
		return kit.DialogSpec{
			Icon:    "alias",
			Title:   i18n.Text("aliasSet"),
			OnClose: call.leave,
			Content: func() {
				ui.Column(c.Context).Gap(16).Children(func() {
					kit.TextField(c, kit.TextFieldSpec{
						ID:        "sdkAliasName",
						Label:     i18n.Text("aliasField"),
						Text:      &alias,
						Monospace: true,
						AutoFocus: true,
						Error:     state.problem,
						OnChange:  func(string) { call.edited() },
						OnSubmit:  func(string) { submit() },
					})
					kit.TextField(c, kit.TextFieldSpec{
						ID:        "sdkAliasVersion",
						Label:     i18n.Text("linkVersionField"),
						Text:      &target,
						Monospace: true,
						OnChange:  func(string) { call.edited() },
						OnSubmit:  func(string) { submit() },
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID:       "sdkAliasSave",
						Icon:     "alias",
						Label:    i18n.Text("aliasSet"),
						Disabled: state.busy,
						OnClick:  submit,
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
	value := variable.Value
	save := &dialogCall{}
	r.showDialog(r.env, "sdkVariable/"+name+"/"+variable.Key, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		chinese := sdkChinese()
		state := save.poll()
		switch {
		case state.done:
			close()
			c.Env.ShowSnackbar(kit.Snack{Text: i18n.Text("saved")})
		case state.dismissed:
			close()
		}
		submit := func() {
			key, text := variable.Key, strings.TrimSpace(value)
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
			Icon:    "options",
			Title:   variable.Label.In(chinese),
			OnClose: save.leave,
			Content: func() {
				ui.Column(c.Context).Gap(12).Children(func() {
					if help := variable.Help.In(chinese); help != "" {
						kit.Label(c, help, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
					}
					kit.Label(c, variable.Key, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace())
					if variable.Kind == remote.VariableURL || variable.Kind == remote.VariableText {
						label := i18n.Text("address")
						if variable.Kind == remote.VariableText {
							label = i18n.Text("variableValue")
						}
						kit.TextField(c, kit.TextFieldSpec{
							ID:        "sdkVariableValue",
							Label:     label,
							Hint:      variable.Example,
							Text:      &value,
							Monospace: true,
							Error:     state.problem,
							OnChange:  func(string) { save.edited() },
							OnSubmit:  func(string) { submit() },
						})
					} else if state.problem != "" {
						kit.Label(c, state.problem, kit.Type(kit.BodyMedium), cs.Error)
					}
					kit.Label(c, i18n.Text("quickPicks"), kit.Type(kit.TitleSmall), cs.OnSurfaceVariant)
					ui.Row(c.Context).Wrap().Gap(8).GapY(8).Children(func() {
						pick := func(id, label, to string) {
							kit.FilterChip(c, kit.ChipSpec{
								ID:       id,
								Label:    label,
								Selected: strings.TrimSpace(value) == to,
								OnClick: func() {
									value = to
									save.edited()
								},
							})
						}
						pick("sdkDefaultValue", i18n.Text("defaultOption"), "")
						for _, preset := range variable.Presets {
							pick("sdkPreset/"+preset.Value, preset.Name.In(chinese), preset.Value)
						}
					})
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID:       "sdkVariableSave",
						Label:    i18n.Text("save"),
						Disabled: state.busy,
						OnClick:  submit,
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
	set := func() {
		r.Do(func(ctx context.Context) error {
			err := r.service.SetVariable(ctx, name, variable.Key, value)
			r.invalidate()
			if err == nil {
				r.say(i18n.Text("saved"))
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
	body := strings.NewReplacer("{key}", variable.Key, "{value}", value).Replace(i18n.Text("variableConfirmBody"))
	r.confirmDialog(env, "sdkVariableConfirm/"+name+"/"+variable.Key, "warning",
		i18n.Text("variableConfirmTitle"), body, i18n.Text("variableConfirmAction"), false, set)
}

// sdkConfirmUninstall asks before a version of the plugin name is uninstalled, and
// then queues it. The question names the plugin and the version, and says what it
// means for the version in use, which the inventory of the frame tells.
func (r *Root) sdkConfirmUninstall(name, version string) {
	r.sdkConfirmDelete("sdkUninstall/"+name+"/"+version, "uninstall", i18n.Text("uninstall"), name+"@"+version,
		func() string { return r.sdkUninstallBody(name, version) }, func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestUninstall, Sdk: name, Version: version})
		})
}

// sdkUninstallBody says what uninstalling a version of the plugin name deletes: its
// files, and for the version in use, that vfox switches to another.
func (r *Root) sdkUninstallBody(name, version string) string {
	inventory, _ := r.service.Inventory().Value()
	if sdk, ok := sdkFindInstalled(inventory.Installed.Value, name); ok && sdk.HasCurrent && sdk.Current == version {
		return i18n.Text("versionUninstallCurrentBody")
	}
	return i18n.Text("versionUninstallBody")
}

// sdkConfirmRemove asks before the plugin is removed, with every version that it
// installed, which the question counts, and then queues the removal. The page of the
// plugin closes with it, since the plugin goes away.
func (r *Root) sdkConfirmRemove(name string) {
	r.sdkConfirmDelete("sdkRemove/"+name, "removePlugin", i18n.Text("remove"), name,
		func() string { return r.sdkRemoveBody(name) }, func() {
			r.runTask(remote.TaskRequest{Operation: remote.RequestRemove, Sdk: name})
			if top, ok := r.app.Top(); ok && top.Kind == app.PageSDK && top.Name == name {
				r.app.Pop()
			}
		})
}

// sdkConfirmDelete asks before something of a plugin is deleted: the dialog is titled
// with what it does, names what it does it to, which is a name that breaks where the
// room is short, and says what is lost, as body says it in the frame that shows it.
// ok runs once the person agrees.
func (r *Root) sdkConfirmDelete(id, icon, label, subject string, body func() string, ok func()) {
	r.showDialog(r.env, id, func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		return kit.DialogSpec{
			Icon:      icon,
			IconError: true,
			Title:     label,
			Content: func() {
				ui.Column(c.Context).Gap(8).Children(func() {
					kit.Label(c, subject, kit.Type(kit.BodyLarge), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Centered())
					kit.Label(c, body(), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable(), kit.Centered())
				})
			},
			Actions: []func(){
				sdkCancelAction(c, close),
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID:     "sdkDeleteConfirm",
						Label:  label,
						Danger: true,
						OnClick: func() {
							close()
							ok()
						},
					})
				},
			},
		}
	})
}

// sdkRemoveBody says what removing the plugin name deletes, with the number of its
// installed versions, once the inventory tells it.
func (r *Root) sdkRemoveBody(name string) string {
	inventory, loaded := r.service.Inventory().Value()
	if !loaded || len(inventory.Installed.Value) == 0 && (inventory.Installed.Loading || inventory.Installed.Error != "") {
		return i18n.Text("sdkRemoveBodyUnread")
	}
	sdk, _ := sdkFindInstalled(inventory.Installed.Value, name)
	switch n := len(sdk.Versions); n {
	case 0:
		return i18n.Text("sdkRemoveBodyNone")
	case 1:
		return i18n.Text("sdkRemoveBodyOne")
	default:
		return message("sdkRemoveBody", "count", n)
	}
}
