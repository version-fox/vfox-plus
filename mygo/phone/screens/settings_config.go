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

// vfox's configuration, as the settings show it: each key in the way that fits it, which is a switch for one that is on or
// off, a dropdown for one of a few values, a text that is edited in a dialog for the others, and a list that is only reset.
// Where the versions are installed is only read, as only vfox+ on the computer moves them, and the mirror of GitHub is
// confirmed, as vfox checks nothing of what comes through it.

import (
	"context"
	"net/url"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The states of the configuration of vfox, as the settings show it.
const (
	configShown = iota
	configFailed
	configLoading
	configBroken
)

// The keys of the configuration that the settings show in their own way.
const (
	configStorageKey = "storage.sdkPath"
	configGithubKey  = "github.baseUrl"
)

// configLabels are the messages that name the keys that the application knows.
var configLabels = map[string]string{
	"proxy.enable": "configProxyEnable", "proxy.url": "configProxyUrl", "registry.address": "configRegistry",
	configStorageKey: "configStorage", configGithubKey: "configGithubBaseUrl",
	"legacyVersionFile.enable": "configLegacyEnable", "legacyVersionFile.strategy": "configLegacyStrategy",
	"cache.availableHookDuration": "configCache", "plugin.http.timeout": "configHttpTimeout",
	"plugin.http.downloadTimeout": "configDownloadTimeout", "gitignore.enable": "configGitignore",
	"path.mode": "configPathMode", "path.preserve": "configPathPreserve",
	"diagnostics.onUse": "configDiagnosticsOnUse", "diagnostics.ignore": "configDiagnosticsIgnore",
}

// configSwitches are the keys that are on or off.
var configSwitches = map[string]bool{
	"proxy.enable": true, "legacyVersionFile.enable": true, "gitignore.enable": true, "diagnostics.onUse": true,
}

// configChoices are the keys that take one of a few values, each with the messages that name them.
var configChoices = map[string][]struct{ value, label string }{
	"legacyVersionFile.strategy": {
		{"specified", "strategySpecified"}, {"latest_installed", "strategyLatestInstalled"}, {"latest_available", "strategyLatestAvailable"},
	},
	"path.mode": {{"legacy", "pathModeLegacy"}, {"baseline", "pathModeBaseline"}, {"aggressive", "pathModeAggressive"}},
}

// configChoiceName is what the value of a key that takes one of a few values is called, or the value itself where it is
// none of them.
func configChoiceName(key, value string) string {
	for _, choice := range configChoices[key] {
		if choice.value == value {
			return tr(choice.label)
		}
	}
	return value
}

// settingsConfigSection is vfox's configuration: each key with its value, and what changes it. The keys are the ones the
// computer has; a key that is not set shows an empty value. A vfox that is too old to change anything shows them only.
func (r *Root) settingsConfigSection(k kit.Ctx) {
	cs := k.Colors()
	res := r.src.inventory.use(k, one{})
	view := r.environments(k)
	readOnly := func() bool { return view().outdated() }
	storage := r.src.storage.followIf(k, func() (one, bool) { return one{}, view().runs() })
	// A computer with an older vfox+ cannot move the installed versions.
	movable := func() bool {
		inventory, _ := res.Get().Value()
		return inventory.Supports(remote.FeatureMoveStorage)
	}
	config := ui.NewMemoFunc(func() remote.Section[[]remote.ConfigEntry] {
		inventory, _ := res.Get().Value()
		return inventory.Config
	}, func(a, b remote.Section[[]remote.ConfigEntry]) bool { return reflect.DeepEqual(a, b) })
	// What was chosen on the switches and dropdowns, by key.
	choices := map[string]*ui.Signal[asked[string]]{}
	keep := func(key string) {
		choices[key] = ui.NewSignal(asked[string]{})
		followComputer(choices[key], func() (string, uint64, bool) {
			answer := res.Get().Answer()
			entries := config.Get().Value
			i := slices.IndexFunc(entries, func(e remote.ConfigEntry) bool { return e.Key == key })
			if i < 0 {
				return "", answer, false
			}
			return entries[i].Value, answer, true
		})
	}
	for key := range configSwitches {
		keep(key)
	}
	for key := range configChoices {
		keep(key)
	}
	state := func() int {
		res := res.Get()
		_, loaded := res.Value()
		config := config.Get()
		switch {
		case !loaded && res.Phase() == app.Failed:
			return configFailed
		case !loaded || (config.Loading && len(config.Value) == 0 && config.Error == ""):
			return configLoading
		case config.Error != "" && len(config.Value) == 0:
			return configBroken
		}
		return configShown
	}
	ui.Column().Style(s.Gap(2)).Children(func() {
		kit.GroupHeader(k, msg("phoneConfig"), nil)
		ui.DynamicOn(state, func(state int) {
			switch state {
			case configFailed:
				kit.Label(k, func() string { return noticeText(app.KindOf(res.Get().Err())) }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
			case configLoading:
				kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
			case configBroken:
				kit.Label(k, func() string { return config.Get().Error }, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
			default:
				entries := func() []remote.ConfigEntry { return config.Get().Value }
				kit.ListGroup(k, func() []kit.ListItemSpec {
					items := make([]kit.ListItemSpec, 0, len(entries()))
					only := readOnly()
					for _, entry := range entries() {
						now := itemOf(entries, func(e remote.ConfigEntry) string { return e.Key }, entry.Key)
						switch {
						case entry.Key == configStorageKey:
							items = append(items, r.settingsStorageItem(k, now, storage, movable))
						case entry.Key == configGithubKey:
							items = append(items, r.settingsGithubItem(k, now, only))
						case configSwitches[entry.Key]:
							items = append(items, r.settingsSwitchItem(k, entry.Key, now, choices[entry.Key], only))
						case configChoices[entry.Key] != nil:
							items = append(items, r.settingsChoiceItem(k, entry.Key, now, choices[entry.Key], only))
						default:
							items = append(items, r.settingsConfigItem(k, entry, now, only))
						}
					}
					return items
				})
			}
		})
	})
}

// emptyValue is what a value that is empty shows, which is not translated.
const emptyValue = "—"

// configName is what a key is called: what the application calls it, or the key itself.
func configName(key string) string {
	if label := configLabels[key]; label != "" {
		return tr(label)
	}
	return key
}

// configTitle is the title of the row of a key, which a widget shows where it is the key itself, as code is shown.
func configTitle(k kit.Ctx, key string) (title string, widget func(func() kit.Color)) {
	if configLabels[key] != "" {
		return configName(key), nil
	}
	return key, func(foreground func() kit.Color) {
		kit.Label(k, key, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
	}
}

// settingsAsk shows value of the key at once, as the person chose it, and has the computer set it; the choice goes back
// where it is refused. current is what the computer says now.
func (r *Root) settingsAsk(choice *ui.Signal[asked[string]], key, current, value string) {
	asking(choice, current, value)
	r.Do(func(ctx context.Context) error {
		err := r.service.PutConfig(ctx, key, value)
		took := r.service.ConfigTook()
		r.later(func() { answered(choice, took, err) })
		return r.sayRefusal(err)
	}, "")
}

// settingsSwitchItem is a key that is on or off, which a press on its row or on its switch changes.
func (r *Root) settingsSwitchItem(
	k kit.Ctx, key string, now func() remote.ConfigEntry, choice *ui.Signal[asked[string]], readOnly bool,
) kit.ListItemSpec {
	title, widget := configTitle(k, key)
	on := func() bool { return chosenValue(choice, now().Value) == "true" }
	change := func(to bool) {
		value := "false"
		if to {
			value = "true"
		}
		r.settingsAsk(choice, key, ui.Untrack(now).Value, value)
	}
	item := kit.ListItemSpec{
		ID: key, Name: title, Title: title, TitleWidget: widget, Subtitle: key,
		// The row has no icon to swell where its setting changes, as the rows of the connection have: the whole row does, which says
		// that something changed in it, and not what, as the others say it. The pulse follows what the switch shows.
		Parts: kit.PulsingParts(k, on),
		Trailing: func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{ID: key + ".switch", On: on(), Label: configName(key), Disabled: readOnly, OnChange: change}
			})
		},
	}
	if !readOnly {
		item.OnClick = func() { change(!ui.Untrack(on)) }
	}
	return item
}

// settingsChoiceItem is a key that takes one of a few values, chosen in a dropdown under it.
func (r *Root) settingsChoiceItem(
	k kit.Ctx, key string, now func() remote.ConfigEntry, choice *ui.Signal[asked[string]], readOnly bool,
) kit.ListItemSpec {
	title, widget := configTitle(k, key)
	return kit.ListItemSpec{
		ID: key, Name: title, Title: title, TitleWidget: widget, Subtitle: key,
		// The row pulses as the choice that the dropdown shows changes: the one that was made, until the computer answers, and then what it says.
		Parts: kit.PulsingParts(k, func() string { return chosenValue(choice, now().Value) }),
		Below: func() {
			kit.Dropdown(k, func() kit.DropdownSpec {
				choices := make([]kit.Choice, len(configChoices[key]))
				for i, choice := range configChoices[key] {
					choices[i] = kit.Choice{Value: choice.value, Label: tr(choice.label)}
				}
				return kit.DropdownSpec{
					ID: key + ".dropdown", Value: chosenValue(choice, now().Value), Choices: choices, Disabled: readOnly,
					OnSelect: func(value string) { r.settingsAsk(choice, key, ui.Untrack(now).Value, value) },
				}
			})
		},
	}
}

// settingsConfigItem is a key that is edited as text, or a list, which is only reset: entry as a binding makes the item,
// and now as it is, which the menu of the item follows.
func (r *Root) settingsConfigItem(k kit.Ctx, entry remote.ConfigEntry, now func() remote.ConfigEntry, readOnly bool) kit.ListItemSpec {
	key, value := entry.Key, entry.Value
	title, widget := configTitle(k, key)
	subtitle := value
	if value == "" {
		subtitle = emptyValue
	}
	if widget == nil {
		subtitle = key + "\n" + subtitle
	}
	lines := 3
	if entry.List {
		subtitle += "\n" + tr("configListReadOnly")
		lines = 5
	}
	item := kit.ListItemSpec{
		ID: key, Name: title, Title: title, TitleWidget: widget, Subtitle: subtitle, SubtitleLines: lines,
		// The spec is made anew with each value, but its pulse is made once with the row: it follows the value as the computer has it.
		Parts: kit.PulsingParts(k, func() string { return now().Value }),
	}
	// Resetting a key that is not set changes nothing, as for an empty list.
	set := value != "" && value != "[]" && value != "map[]"
	if readOnly || entry.List && !set {
		return item
	}
	item.Trailing = func() {
		kit.IconButton(k, func() kit.IconButtonSpec {
			entry := now()
			var menu []kit.MenuItem
			// vfox cannot set a list with `vfox config`: it is reset only.
			if !entry.List {
				menu = append(menu, kit.MenuItem{
					Label: tr("phoneConfigEdit"), Icon: "vfoxConfig", OnClick: func() { r.settingsEditConfig(k, entry.Key, entry.Value) },
				})
			}
			if entry.List {
				menu = append(menu, kit.MenuItem{
					Label: tr("phoneReset"), Icon: "legacyFiles", Danger: true, OnClick: func() { r.settingsConfirmListReset(k.Env, entry) },
				})
			} else if entry.Value != "" {
				menu = append(menu, kit.MenuItem{
					Label: tr("phoneReset"), Icon: "legacyFiles", OnClick: func() { r.settingsResetConfig(entry.Key, entry.Value) },
				})
			}
			return kit.IconButtonSpec{
				ID: "more", Icon: "more", Tooltip: tr("phoneActions"), Name: tr("phoneActions") + ": " + configName(entry.Key), Menu: menu,
			}
		})
	}
	return item
}

// settingsEditConfig opens the dialog that changes the value of a key. The field starts
// with the value the key has; an empty value resets the key.
func (r *Root) settingsEditConfig(k kit.Ctx, key, value string) {
	place := r.service.Place()
	r.showDialog(k.Env, "set-config-edit", func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		draft := ui.NewSignal(value)
		call := newDialogCall()
		call.close = closeDialog
		call.ok = func() { c.Env.ShowSnackbar(kit.Snack{Text: once("settingsSaved"), Where: r.onceLeft(place)}) }
		save := func() {
			text := strings.TrimSpace(draft.Peek())
			if text == "" {
				closeDialog()
				r.settingsResetConfig(key, value)
				return
			}
			r.submit(call, func(ctx context.Context) error { return r.service.PutConfig(ctx, key, text) })
		}
		return kit.DialogSpec{
			Icon: "vfoxConfig", Title: key, OnClose: call.leave,
			Content: func() {
				kit.Label(c, msg("phoneSetConfigEdit"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Breakable())
				kit.TextField(c, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "config-value", Label: key, Text: draft, Monospace: true, MaxLines: 4, Error: call.problem.Get(),
						OnChange: func(string) { call.edited() },
						OnSubmit: func(string) { save() },
					}
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "save", Kind: kit.FilledButton, Label: tr("actionSave"), Disabled: call.busy.Get(), OnClick: save}
					})
				},
			},
		}
	})
}

// settingsResetConfig takes a key back to its default, and offers its value back, where it had one.
func (r *Root) settingsResetConfig(key, value string) {
	subject := r.subjectOf(key)
	place := subject.place
	// The changes of the key, the reset among them, which an Undo expects no more of: one that is asked for since stays,
	// though the computer may not have made it yet.
	writes := r.service.ConfigWrites(place, key) + 1
	r.Do(func(ctx context.Context) error {
		if err := r.service.DeleteConfigAt(ctx, place, key); err != nil {
			return r.sayRefusal(err)
		}
		if value == "" {
			return nil
		}
		// What the reset left, which the Undo writes the value back over only while it is there still: where it cannot be
		// read, nothing is offered, as an Undo could not tell whether the value was set again since.
		after, unread := r.configAt(ctx, place, key)
		r.later(func() {
			snack := kit.Snack{Text: once("configWasReset", "key", key), Group: undoGroup(place, "config", key)}
			if unread == nil {
				snack.Action = once("actionUndo")
				snack.OnAction = func() {
					r.service.DoUndo(func(ctx context.Context) error {
						now, err := r.configAt(ctx, place, key)
						if err != nil {
							return r.unchecked(subject, err)
						}
						if now != after || r.service.ConfigWrites(place, key) != writes {
							r.sayLeft(subject, once("undoChangedSince"))
							return nil
						}
						return r.writeFailed(subject, r.service.PutConfigAt(ctx, place, key, value))
					})
				}
			}
			r.offer(place, snack)
		})
		return nil
	}, "")
}

// settingsConfirmListReset asks before a list that is set in config.yaml is reset, which cannot be set again from here.
func (r *Root) settingsConfirmListReset(env *kit.Env, entry remote.ConfigEntry) {
	r.confirmDialog(env, "set-list-reset", "legacyFiles",
		msg("configResetListTitle", "key", entry.Key), msg("configResetListBody", "value", entry.Value), msg("phoneReset"), true,
		func() {
			r.Do(func(ctx context.Context) error { return r.sayRefusal(r.service.DeleteConfig(ctx, entry.Key)) }, "")
		})
}

// settingsStorageItem says where vfox installs the versions, which only vfox+ on the computer moves: a path that is typed
// on a phone would leave the installed versions behind. A move that was interrupted is said in the colour of errors, and
// where the computer can move them (movable), that it does.
func (r *Root) settingsStorageItem(
	k kit.Ctx, now func() remote.ConfigEntry, storage func() app.Resource[remote.Storage], movable func() bool,
) kit.ListItemSpec {
	cs := k.Colors()
	// A computer with an older vfox+ says nothing of the folder: the setting says what it is set to.
	folder := func() string {
		if read, ok := storage().Value(); ok && read.Path != "" {
			return read.Path
		}
		if value := now().Value; value != "" {
			return value
		}
		return tr("configStorageHint")
	}
	pending := func() string {
		read, _ := storage().Value()
		return read.Pending
	}
	return kit.ListItemSpec{
		ID: configStorageKey, Name: tr("configStorage"), Title: tr("configStorage"),
		// The row pulses as the setting changes, which the move of the versions does at its end, and not as the folder that it shows is
		// read (folder), which a row that is made with the setting would take for a change of its own.
		Parts: kit.PulsingParts(k, func() string { return now().Value }),
		SubtitleWidget: func(foreground func() kit.Color) {
			ui.Column().Style(s.Gap(4)).Children(func() {
				kit.Label(k, folder, kit.Type(kit.BodyMedium), foreground, kit.Monospace(), kit.Breakable(), kit.Selectable())
				ui.Show(func() bool { return pending() != "" }, func() {
					kit.Label(k, func() string { return tr("storageInterrupted", "path", pending()) },
						kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
				})
				ui.Show(movable, func() {
					kit.Label(k, msg("storageMoveOnComputer"), kit.Type(kit.BodySmall), foreground, kit.Breakable())
				})
			})
		},
	}
}

// githubMirrorPreset is the mirror of GitHub that the dialog offers.
const githubMirrorPreset = "https://gh-proxy.org/https://github.com"

// validMirror reports whether address is one that vfox can download through: http or https, with a host.
func validMirror(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" &&
		!strings.ContainsAny(address, " \t\r\n")
}

// settingsGithubItem is the mirror of GitHub that vfox downloads its upgrades and plugins through, or that it downloads
// from github.com itself, and the button that changes it.
func (r *Root) settingsGithubItem(k kit.Ctx, now func() remote.ConfigEntry, readOnly bool) kit.ListItemSpec {
	value := now().Value
	subtitle := value
	if value == "" {
		subtitle = tr("configGithubBaseUrlHint")
	}
	item := kit.ListItemSpec{
		ID: configGithubKey, Name: tr("configGithubBaseUrl"), Title: tr("configGithubBaseUrl"), Subtitle: subtitle, SubtitleLines: 3,
		Parts: kit.PulsingParts(k, func() string { return now().Value }),
		Wrap:  true,
	}
	if readOnly {
		return item
	}
	item.Trailing = func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "changeGithub", Kind: kit.TonalButton, Label: tr("optionsVariableChange"),
				Name:    tr("optionsVariableChange") + ": " + tr("configGithubBaseUrl"),
				OnClick: func() { r.settingsAskGithub(ui.Untrack(now).Value) },
			}
		})
	}
	return item
}

// settingsAskGithub asks for the mirror of GitHub, which the preset fills in, says what a mirror can do, and saves it once
// the person has confirmed it; an empty field goes back to github.com itself.
func (r *Root) settingsAskGithub(current string) {
	place := r.service.Place()
	r.showDialog(r.env, "set-github", func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		address, problem := ui.NewSignal(current), ui.NewSignal("")
		call := newDialogCall()
		call.close = close
		call.ok = func() { c.Env.ShowSnackbar(kit.Snack{Text: once("settingsSaved"), Where: r.onceLeft(place)}) }
		submit := func() {
			chosen := strings.TrimRight(strings.TrimSpace(address.Peek()), "/")
			switch {
			case chosen == current:
				close()
			case chosen == "":
				close()
				r.settingsResetConfig(configGithubKey, current)
			case !validMirror(chosen):
				problem.Set(once("configGithubBaseUrlInvalid"))
			default:
				r.confirmDialog(c.Env, "set-github-confirm", "mirror", msg("configGithubBaseUrlConfirmTitle"),
					func() string { return chosen + "\n\n" + tr("configGithubBaseUrlWarning") }, msg("actionSave"), false, func() {
						r.submit(call, func(ctx context.Context) error { return r.service.PutConfig(ctx, configGithubKey, chosen) })
					})
			}
		}
		return kit.DialogSpec{
			Icon: "mirror", TitleFunc: msg("configGithubBaseUrl"), OnClose: call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.TextField(c, func() kit.TextFieldSpec {
						found := problem.Get()
						if found == "" {
							found = call.problem.Get()
						}
						return kit.TextFieldSpec{
							ID: "set-github-address", Label: tr("configGithubBaseUrl"), Hint: addressHint, Text: address, Monospace: true,
							Keyboard: ui.KeyboardURL, AutoFocus: true, Error: found, MaxLines: 3,
							OnChange: func(string) {
								problem.Set("")
								call.edited()
							},
							OnSubmit: func(string) { submit() },
						}
					})
					ui.Row().Children(func() {
						kit.FilterChip(c, func() kit.ChipSpec {
							return kit.ChipSpec{
								ID: "preset", Label: githubMirrorPreset, Selected: strings.TrimSpace(address.Get()) == githubMirrorPreset,
								OnClick: func() {
									address.Set(githubMirrorPreset)
									problem.Set("")
									call.edited()
								},
							}
						})
					})
					kit.Label(c, msg("configGithubBaseUrlWarning"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "save", Kind: kit.FilledButton, Label: tr("actionSave"), Disabled: call.busy.Get(), OnClick: submit}
					})
				},
			},
		}
	})
}
