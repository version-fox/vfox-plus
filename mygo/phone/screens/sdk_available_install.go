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

// The other ways to add a version of an SDK, which the web's "More ways to add" menu
// offers: installing by a name that the person types, detecting an installation and
// linking it, and linking an SDK that is on the computer already.

// The ways to add a version of an SDK besides downloading it, which the menu of the
// "Add version" button of its page offers: installing it by a name that the person
// types, and linking an SDK that is on the computer already (see
// page_sdk_detect.go).

import (
	"cmp"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// availNameForm is what the install-by-name dialog keeps while it is open: the name
// that is typed, the message of the check that refused it, and whether to use the
// version after it is installed.
type availNameForm struct {
	text string
	err  string
	use  bool
}

// availOpenInstallName opens the dialog that installs a version of the plugin name by
// the name that the person types. The plugin's profile suggests names, and its guide
// explains them. The name is checked as the desktop checks it, before it is sent: a name that is
// a path is refused here, and the computer never hears of it.
func (r *Root) availOpenInstallName(env *kit.Env, name string, profile *remote.Profile, initial string) {
	form := &availNameForm{text: initial}
	call := &dialogCall{}
	r.showDialog(env, "availInstallName", func(c kit.Ctx, close func()) kit.DialogSpec {
		state := call.poll()
		if state.done || state.dismissed {
			close()
		}
		// What is typed changes: what was said of it goes.
		edited := func() {
			form.err = ""
			call.edited()
		}
		submit := func() {
			version := availTrim(form.text)
			switch {
			case version == "":
				form.err = i18n.Text("installNameRequired")
			case !availValidSpec(version):
				form.err = i18n.Text("installNameInvalid")
			default:
				r.submitTask(call, remote.TaskRequest{Operation: remote.RequestInstall, Sdk: name, Version: version, Use: form.use})
			}
		}
		guide := ""
		if profile != nil {
			guide = profile.Guide.In(availChinese())
		}
		return kit.DialogSpec{
			Icon:    "terminal",
			Title:   i18n.Text("installNameTitle", "name", name),
			OnClose: call.leave,
			Content: func() {
				ui.Column(c.Context).Gap(12).Children(func() {
					kit.TextField(c, kit.TextFieldSpec{
						ID:        "name",
						Label:     i18n.Text("installNameField"),
						Text:      &form.text,
						Monospace: true,
						Helper:    guide,
						Error:     cmp.Or(form.err, state.problem),
						AutoFocus: true,
						OnChange:  func(string) { edited() },
						OnSubmit:  func(string) { submit() },
					})
					if profile != nil && len(profile.Shorthands) > 0 {
						availShorthands(c, profile.Shorthands, form, edited)
					}
					availSwitch(c, "use", i18n.Text("installUseAfter"), form.use, func(on bool) {
						form.use = on
						call.edited()
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: close})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID: "install", Kind: kit.FilledButton, Label: i18n.Text("versionInstall"), Icon: "install", Disabled: state.busy, OnClick: submit,
					})
				},
			},
		}
	})
}

// availShorthands builds the names that the plugin suggests: a chip for each, which
// puts it in the field and runs edited, and the meaning of the name that the field
// holds, when the plugin says what it means.
func availShorthands(c kit.Ctx, shorthands []remote.Shorthand, form *availNameForm, edited func()) {
	text := availTrim(form.text)
	ui.Column(c.Context).Gap(8).Children(func() {
		kit.Label(c, i18n.Text("installNameExamples"), kit.Type(kit.LabelLarge), c.Colors().OnSurfaceVariant)
		ui.Row(c.Context).Wrap().Gap(8).GapY(8).Children(func() {
			for _, shorthand := range shorthands {
				kit.FilterChip(c, kit.ChipSpec{
					ID:       shorthand.Name,
					Label:    shorthand.Name,
					Selected: text == shorthand.Name,
					OnClick: func() {
						form.text = shorthand.Name
						edited()
					},
				})
			}
		})
		if found, ok := availShorthand(shorthands, text); ok {
			kit.Label(c, found.Meaning.In(availChinese()), kit.Type(kit.BodyLarge), c.Colors().OnSurface, kit.Lines(3))
		}
	})
}

// availSwitch is a row of a dialog: the label of a switch, and the switch that it names.
func availSwitch(c kit.Ctx, id, label string, on bool, change func(bool)) {
	ui.Row(c.Context).AlignItems(ui.Center).Gap(16).Children(func() {
		kit.Label(c, label, kit.Type(kit.BodyLarge), c.Colors().OnSurface, kit.Lines(2)).Grow(1).Shrink(1)
		kit.Switch(c, kit.SwitchSpec{ID: id, On: on, OnChange: change, Label: label})
	})
}

// availLinkForm is what the link dialog keeps while it is open.
type availLinkForm struct {
	version string
	folder  string
	force   bool
	// problem says why the computer refused the link that the form proposes, until
	// its name is changed.
	problem string
}

// availOpenLink opens the dialog that links an SDK which is on the computer already: the
// name of its version, the folder of the SDK, which is on the computer and not on this
// phone, and whether a version that is linked already is pointed at the folder again.
func (r *Root) availOpenLink(env *kit.Env, name string) {
	r.availOpenLinkForm(env, "availLink", name, &availLinkForm{})
}

// availOpenLinkForm opens, as the dialog id, the dialog that links an SDK of the plugin
// name, filled in with form.
func (r *Root) availOpenLinkForm(env *kit.Env, id, name string, form *availLinkForm) {
	call := &dialogCall{}
	r.showDialog(env, id, func(c kit.Ctx, close func()) kit.DialogSpec {
		state := call.poll()
		if state.done || state.dismissed {
			close()
		}
		ready := func() bool {
			return availTrim(form.version) != "" && availTrim(form.folder) != ""
		}
		submit := func() {
			if !ready() {
				return
			}
			form.problem = ""
			r.submitTask(call, remote.TaskRequest{
				Operation: remote.RequestLink,
				Sdk:       name,
				Version:   availTrim(form.version),
				Path:      availTrim(form.folder),
				Force:     form.force,
			})
		}
		return kit.DialogSpec{
			Icon:    "link",
			Title:   i18n.Text("phoneLinkPathTitle"),
			OnClose: call.leave,
			Content: func() {
				ui.Column(c.Context).Gap(12).Children(func() {
					kit.TextField(c, kit.TextFieldSpec{
						ID:        "linkVersion",
						Label:     i18n.Text("linkVersionField"),
						Text:      &form.version,
						Monospace: true,
						AutoFocus: true,
						// Why the computer refused, the name that the form proposed first.
						Error: cmp.Or(state.problem, form.problem),
						OnChange: func(string) {
							form.problem = ""
							call.edited()
						},
						OnSubmit: func(string) { submit() },
					})
					kit.TextField(c, kit.TextFieldSpec{
						ID:        "linkFolder",
						Label:     i18n.Text("linkPathField"),
						Text:      &form.folder,
						Monospace: true,
						Helper:    i18n.Text("linkPathHelp"),
						OnChange:  func(string) { call.edited() },
						OnSubmit:  func(string) { submit() },
					})
					kit.Label(c, i18n.Text("phoneAvailPathOnComputer"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Lines(2))
					availSwitch(c, "linkForce", i18n.Text("linkForce"), form.force, func(on bool) {
						form.force = on
						call.edited()
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: close})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID: "link", Kind: kit.FilledButton, Label: i18n.Text("linkConfirm"), Icon: "link",
						Disabled: !ready() || state.busy, OnClick: submit,
					})
				},
			},
		}
	})
}
