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

// The mirror of GitHub that vfox downloads its upgrades and its plugins through (`github.baseUrl`,
// docs/en/dev/ui-spec.md#settings). vfox checks nothing of what comes through it, so that a mirror is saved only once the
// person has confirmed it.

package ui

import (
	"net/url"
	"strings"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// githubMirrorPreset is the mirror that the dialog offers.
const githubMirrorPreset = "https://gh-proxy.org/https://github.com"

// validMirror reports whether address is one that vfox can download through: http or https, with a host.
func validMirror(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" &&
		!strings.ContainsAny(address, " \t\r\n")
}

// githubItem is the row of the mirror of GitHub: the address, or that vfox downloads from github.com itself, and the
// button that changes it.
func (a *App) githubItem(k kit.Ctx, model *state.EnvModel) kit.ListItemSpec {
	store := a.mirror.env(model).config
	// The row pulses as the setting changes, whoever changes it: it follows what the configuration holds, which it reads again each time (the
	// spec is made anew with each value, but its pulse is made once with the row), and a value that is read again as it was is no change.
	valueNow := func() string { return store.Get().valueFor(keyGithubBaseURL) }
	current := valueNow()
	subtitle := current
	if current == "" {
		subtitle = a.T("configGithubBaseUrlHint")
	}
	return kit.ListItemSpec{
		ID: keyGithubBaseURL, Title: a.T("configGithubBaseUrl"), Subtitle: subtitle,
		Leading: kit.PulsingIcon(k, "mirror", valueNow), Parts: kit.PulsingParts(k, valueNow),
		Wrap: a.wideSettingsWrap(),
		Trailing: func() {
			mui.Show(func() bool { return !a.readOnly(model) }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "change-github", Kind: kit.TonalButton, Label: a.T("optionsVariableChange"),
						Name:     a.T("optionsVariableChange") + ": " + a.T("configGithubBaseUrl"),
						Disabled: store.Get().Saving[keyGithubBaseURL], OnClick: func() { a.askGithubMirror(model) },
					}
				})
			})
		},
	}
}

// saveGithubMirror stores the mirror, none for github.com itself, which Undo takes back to the one before.
func (a *App) saveGithubMirror(model *state.EnvModel, address, previous string) {
	config := model.VfoxConfig
	if address == "" {
		a.resetConfig(model, keyGithubBaseURL, previous, nil)
		return
	}
	a.saveConfig(model, func() error { return config.Set(keyGithubBaseURL, address) }, nil)
}

// askGithubMirror asks for the mirror of GitHub, which the preset fills in, says what a mirror can do, and saves it once
// the person has confirmed it.
func (a *App) askGithubMirror(model *state.EnvModel) {
	current := a.mirror.env(model).config.Peek().valueFor(keyGithubBaseURL)
	a.env.ShowDialog("github-mirror", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		address, problem := mui.NewSignal(current), mui.NewSignal("")
		submit := func() {
			chosen := strings.TrimRight(strings.TrimSpace(address.Peek()), "/")
			switch {
			case chosen == current:
				closeDialog()
			case chosen == "":
				closeDialog()
				a.saveGithubMirror(model, "", current)
			case !validMirror(chosen):
				problem.Set(a.T("configGithubBaseUrlInvalid"))
			default:
				closeDialog()
				a.confirm("github-mirror-confirm", confirmation{
					Icon: "mirror", Title: a.says("configGithubBaseUrlConfirmTitle"),
					Body:         func() string { return chosen + "\n\n" + a.T("configGithubBaseUrlWarning") },
					ConfirmLabel: a.says("actionSave"),
					OnConfirm:    func() { a.saveGithubMirror(model, chosen, current) },
				})
			}
		}
		return kit.DialogSpec{
			Icon: "mirror", TitleFunc: func() string { return a.T("configGithubBaseUrl") }, MaxWidth: 560,
			Content: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "address", Label: a.T("configGithubBaseUrl"), Hint: a.T("configGithubBaseUrlHint"), Error: problem.Get(),
						AutoFocus: true, Text: address, Monospace: true, OnSubmit: func(string) { submit() },
						OnChange: func(string) { problem.Set("") },
					}
				})
				mui.Row().Children(func() {
					kit.FilterChip(k, func() kit.ChipSpec {
						return kit.ChipSpec{
							ID: "preset", Label: githubMirrorPreset, Selected: strings.TrimSpace(address.Get()) == githubMirrorPreset,
							OnClick: func() {
								address.Set(githubMirrorPreset)
								problem.Set("")
							},
						}
					})
				})
				kit.Label(k, func() string { return a.T("configGithubBaseUrlWarning") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant,
					kit.Breakable())
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: a.T("actionSave"), OnClick: submit}
					})
				},
			},
		}
	})
}
