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

// The options tab of an SDK's page, for a plugin with a profile: the variables the
// plugin reads, the version files it may read, its aliases, and its notes and its
// documents.

import (
	"reflect"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The keys of the vfox configuration that the version files use, and their values.
const (
	sdkLegacyEnableKey   = "legacyVersionFile.enable"
	sdkLegacyStrategyKey = "legacyVersionFile.strategy"
)

// The states of the profile on the options tab.
const (
	profileReady = iota
	profileFailed
	profileLoading
	profileNone
)

// sdkOptionsTab is the options tab. It shows what the profile holds, in the order
// of the web interface: the variables, the version files, the aliases, the notes and
// the documents. It waits for the profile, and asks again when the computer failed.
func (r *Root) sdkOptionsTab(k kit.Ctx, data sdkData) {
	state := func() int {
		profile := data.profile()
		value, loaded := profile.Value()
		switch {
		case !loaded && profile.Err() != nil:
			return profileFailed
		case !loaded:
			return profileLoading
		case value == nil:
			return profileNone
		}
		return profileReady
	}
	ui.DynamicOn(state, func(state int) {
		switch state {
		case profileFailed:
			r.sdkFailed(k, func() string { return sdkErrorText(data.profile().Err()) })
		case profileLoading:
			sdkLoading(k)
		case profileReady:
			r.sdkOptions(k, data)
		}
	})
}

// sdkOptions are the options of a plugin whose profile has loaded.
func (r *Root) sdkOptions(k kit.Ctx, data sdkData) {
	profile := ui.NewMemoFunc(func() remote.Profile {
		value, _ := data.profile().Value()
		if value == nil {
			return remote.Profile{}
		}
		return *value
	}, func(a, b remote.Profile) bool { return reflect.DeepEqual(a, b) })
	variableLimit := ui.NewSignal(sdkPageSize)
	aliasLimit := ui.NewSignal(sdkPageSize)
	// A vfox that is too old shows the options and changes none of its configuration. The
	// variables are those of vfox+, which runs vfox with them.
	readOnly := func() bool { return data.view().outdated() }
	ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Padding(0, 16, 24, 16), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return len(profile.Get().Variables) > 0 }, func() {
				r.sdkVariables(k, data.name, func() []remote.Variable { return profile.Get().Variables }, variableLimit)
			})
			ui.Show(func() bool { return len(profile.Get().LegacyFiles) > 0 }, func() {
				r.sdkLegacy(k, profile.Get, data.inventory, readOnly)
			})
			r.sdkAliases(k, data, aliasLimit)
			ui.Show(func() bool { return len(profile.Get().Tips) > 0 }, func() {
				r.sdkTips(k, func() []remote.Text { return profile.Get().Tips })
			})
			ui.Show(func() bool { return len(profile.Get().Docs) > 0 }, func() {
				r.sdkDocs(k, func() []remote.Link { return profile.Get().Docs })
			})
		})
	})
}

// sdkVariables is the list of the plugin's variables, a page at a time, each with
// what it is set to now.
func (r *Root) sdkVariables(k kit.Ctx, name string, variables func() []remote.Variable, limit *ui.Signal[int]) {
	kit.GroupHeader(k, msg("optionsVariables"), nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		all := variables()
		shown := min(limit.Get(), len(all))
		rows := make([]kit.ListItemSpec, 0, shown)
		for _, variable := range all[:shown] {
			rows = append(rows, r.sdkVariableRow(k, name, variable, itemOf(variables, variableKey, variable.Key)))
		}
		return rows
	})
	remaining := func() int { return len(variables()) - min(limit.Get(), len(variables())) }
	ui.Show(func() bool { return remaining() > 0 }, func() {
		sdkShowMore(k, "sdkVariables", remaining, limit)
	})
}

// variableKey is the key of a variable of a plugin.
func variableKey(variable remote.Variable) string { return variable.Key }

// itemOf returns the item whose key is want among those that items gives, which a
// binding follows: the parts of a row show the item of its key as it is now. It gives
// the item that it gave last once there is none.
func itemOf[T any, K comparable](items func() []T, key func(T) K, want K) func() T {
	var last T
	return func() T {
		for _, item := range items() {
			if key(item) == want {
				last = item
				return item
			}
		}
		return last
	}
}

// sdkVariableRow is the row of a variable: its label, a tag when it is advanced, its
// key, what it is set to, and the button that changes it. A tap on the row changes it
// too. variable is the variable as a binding makes the row, and now gives it as it is,
// which the parts of the row follow.
func (r *Root) sdkVariableRow(k kit.Ctx, name string, variable remote.Variable, now func() remote.Variable) kit.ListItemSpec {
	chinese := sdkChinese()
	title := variable.Label.In(chinese)
	item := kit.ListItemSpec{
		ID:      variable.Key,
		Name:    title,
		OnClick: func() { r.sdkOpenVariable(name, variable) },
		TitleWidget: func(foreground func() kit.Color) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				kit.Label(k, func() string { return now().Label.In(chinese) }, kit.Type(kit.BodyLarge), foreground, kit.Breakable())
				ui.Show(func() bool { return now().Advanced }, func() {
					kit.Tag(k, func() kit.TagSpec { return kit.TagSpec{Label: tr("optionsVariableAdvanced")} })
				})
			})
		},
		SubtitleWidget: func(foreground func() kit.Color) {
			ui.Column().Style(s.Gap(2), s.Align(s.Start)).Children(func() {
				kit.Label(k, variable.Key, kit.Type(kit.BodyMedium), foreground, kit.Monospace(), kit.Breakable())
				kit.Label(k, func() string { return sdkVariableValue(now(), chinese) }, kit.Type(kit.BodyMedium), foreground, kit.Breakable())
			})
		},
	}
	// A variable that is on or off is a switch.
	toggle := func() {
		variable := now()
		next := variable.On
		if variable.Value == variable.On {
			next = variable.Off
		}
		r.sdkChangeVariable(k.Env, name, variable, next)
	}
	if variable.Kind == remote.VariableToggle {
		item.OnClick = toggle
	}
	item.Trailing = func() {
		ui.DynamicOn(func() bool { return now().Kind == remote.VariableToggle }, func(isToggle bool) {
			if isToggle {
				kit.Switch(k, func() kit.SwitchSpec {
					variable := now()
					return kit.SwitchSpec{
						ID: "sdkToggle/" + variable.Key, On: variable.Value == variable.On, Label: variable.Label.In(chinese),
						OnChange: func(bool) { toggle() },
					}
				})
				return
			}
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID:      "sdkChange",
					Kind:    kit.TonalButton,
					Label:   tr("optionsVariableChange"),
					OnClick: func() { r.sdkOpenVariable(name, now()) },
				}
			})
		})
	}
	return item
}

// sdkVariableValue says what a variable is set to: the name of the preset that holds
// its value, and the value; "Default" when it is not set.
func sdkVariableValue(variable remote.Variable, chinese bool) string {
	if variable.Value == "" {
		return tr("optionsVariableUnset")
	}
	for _, preset := range variable.Presets {
		if preset.Value == variable.Value {
			return preset.Name.In(chinese) + " · " + variable.Value
		}
	}
	return variable.Value
}

// sdkLegacy is the switch that lets vfox read the version files of other tools, and,
// when the plugin says which version a file names, the choice of that version. The
// two settings are keys of the vfox configuration.
func (r *Root) sdkLegacy(
	k kit.Ctx, profile func() remote.Profile, inventory func() app.Resource[remote.Inventory], readOnly func() bool,
) {
	config := func(key string) string {
		inv, _ := inventory().Value()
		return sdkConfigValue(inv, key)
	}
	kit.GroupHeader(k, msg("optionsLegacy"), nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		items := []kit.ListItemSpec{{
			ID:       "sdkLegacyEnable",
			Name:     tr("configLegacyEnable"),
			Title:    tr("configLegacyEnable"),
			Subtitle: sdkJoin(" · ", profile().LegacyFiles...),
			Trailing: func() {
				kit.Switch(k, func() kit.SwitchSpec {
					return kit.SwitchSpec{
						ID:       "sdkLegacySwitch",
						On:       config(sdkLegacyEnableKey) == "true",
						Label:    tr("configLegacyEnable"),
						Disabled: readOnly(),
						OnChange: func(on bool) {
							r.sdkPutConfig(sdkLegacyEnableKey, strconv.FormatBool(on))
						},
					}
				})
			},
		}}
		if profile().LegacyStrategy {
			items = append(items, kit.ListItemSpec{
				ID:    "sdkLegacyStrategy",
				Name:  tr("configLegacyStrategy"),
				Title: tr("configLegacyStrategy"),
				Trailing: func() {
					// A choice cannot be disabled: where it is not made, it is said.
					ui.Show(readOnly, func() {
						name := func() string { return configChoiceName(sdkLegacyStrategyKey, config(sdkLegacyStrategyKey)) }
						kit.Label(k, name, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
					}, func() {
						r.sdkLegacyChoice(k, config)
					})
				},
			})
		}
		return items
	})
}

// sdkLegacyChoice is the choice of which version a file of another tool names.
func (r *Root) sdkLegacyChoice(k kit.Ctx, config func(string) string) {
	kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
		// The values that vfox takes, as the settings offer them.
		segments := make([]kit.Segment, len(configChoices[sdkLegacyStrategyKey]))
		for i, choice := range configChoices[sdkLegacyStrategyKey] {
			segments[i] = kit.Segment{Value: choice.value, Label: tr(choice.label)}
		}
		return kit.ButtonGroupSpec{
			ID:       "sdkStrategy",
			Segments: segments,
			Selected: config(sdkLegacyStrategyKey),
			OnSelect: func(value string) {
				r.sdkPutConfig(sdkLegacyStrategyKey, value)
			},
		}
	})
}

// sdkAliases is the list of the aliases of the plugin, each with the button that
// removes it, and the row that names a new one. The aliases come from the computer
// when they are read; the list says so while they are not there yet. There is none
// while vfox does not run, which is not asked then, nor where it is too old, which
// cannot say them (see environmentView.ready).
func (r *Root) sdkAliases(k kit.Ctx, data sdkData, limit *ui.Signal[int]) {
	name := data.name
	ui.Show(func() bool { return data.view().ready() }, func() {
		res := r.src.aliases.use(k, name)
		aliases := func() []remote.VersionAlias {
			aliases, _ := res.Get().Value()
			return aliases
		}
		kit.GroupHeader(k, msg("aliasTitle"), nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			var rows []kit.ListItemSpec
			listed, loaded := res.Get().Value()
			switch {
			case !loaded && res.Get().Err() != nil:
				rows = append(rows, kit.ListItemSpec{
					ID:       "sdkAliasesFailed",
					Name:     tr("phoneFailed"),
					Title:    tr("phoneFailed"),
					Subtitle: sdkErrorText(res.Get().Err()),
					Trailing: func() {
						kit.Button(k, kit.ButtonSpec{
							ID:      "sdkAliasesRetry",
							Kind:    kit.TonalButton,
							Label:   tr("actionRetry"),
							OnClick: r.service.Refresh,
						})
					},
				})
			case !loaded:
				rows = append(rows, kit.ListItemSpec{ID: "sdkAliasesLoading", Name: tr("loading"), Title: tr("loading")})
			default:
				for _, alias := range listed[:min(limit.Get(), len(listed))] {
					rows = append(rows, r.sdkAliasRow(k, name, alias))
				}
			}
			return append(rows, kit.ListItemSpec{
				ID:      "sdkAliasAdd",
				Name:    tr("aliasSet"),
				Title:   tr("aliasSet"),
				Leading: func(foreground func() kit.Color) { kit.Icon(k, "add", 24, foreground, 0) },
				OnClick: func() { r.sdkOpenAlias(name, "") },
			})
		})
		remaining := func() int { return len(aliases()) - min(limit.Get(), len(aliases())) }
		ui.Show(func() bool { return remaining() > 0 }, func() {
			sdkShowMore(k, "sdkAliases", remaining, limit)
		})
	})
}

// sdkAliasRow is the row of an alias: the alias, the version it names, and the button
// that removes the alias, which Undo names again.
func (r *Root) sdkAliasRow(k kit.Ctx, name string, alias remote.VersionAlias) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:   alias.Alias,
		Name: alias.Alias,
		TitleWidget: func(foreground func() kit.Color) {
			kit.Label(k, alias.Alias, kit.Type(kit.BodyLarge), foreground, kit.Monospace(), kit.Breakable())
		},
		Subtitle: alias.Target,
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID:      "sdkAliasUnset",
					Kind:    kit.TextButton,
					Label:   tr("aliasUnset"),
					OnClick: func() { r.sdkUnsetAlias(name, alias) },
				}
			})
		},
	}
}

// sdkUnsetAlias removes an alias of the plugin name, and offers it back.
func (r *Root) sdkUnsetAlias(name string, alias remote.VersionAlias) {
	// The target is written with the plugin, as go@1.22.0.
	version := alias.Target
	if _, after, ok := strings.Cut(version, "@"); ok {
		version = after
	}
	r.queueUndoable(
		remote.TaskRequest{Operation: remote.RequestAliasUnset, Sdk: name, Alias: alias.Alias},
		remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: name, Alias: alias.Alias, Version: version},
		r.noAlias(name, alias.Alias), once("aliasRemoved", "alias", alias.Alias), once("undoItemAlias", "name", name, "alias", alias.Alias),
		"alias", name, alias.Alias)
}

// sdkTips is the list of the notes that the plugin gives.
func (r *Root) sdkTips(k kit.Ctx, tips func() []remote.Text) {
	kit.GroupHeader(k, msg("optionsTips"), nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		all := tips()
		rows := make([]kit.ListItemSpec, 0, len(all))
		for i, tip := range all {
			text := sdkText(tip)
			rows = append(rows, kit.ListItemSpec{ID: i, Name: text, Title: text})
		}
		return rows
	})
}

// sdkDocs is the list of the documents of the plugin. A tap opens one in the browser.
func (r *Root) sdkDocs(k kit.Ctx, docs func() []remote.Link) {
	c := ui.Current()
	kit.GroupHeader(k, msg("optionsDocs"), nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		all := docs()
		rows := make([]kit.ListItemSpec, 0, len(all))
		for _, doc := range all {
			title := sdkText(doc.Title)
			address := sdkText(doc.URL)
			rows = append(rows, kit.ListItemSpec{
				// The row is that of the document, not of its place, which an updated plugin may change.
				ID:    doc,
				Name:  title,
				Title: title,
				Trailing: func() {
					kit.Icon(k, "openInNew", 24, k.Colors().OnSurfaceVariant, 0)
				},
				OnClick: func() { r.sdkOpenLink(c, address) },
			})
		}
		return rows
	})
}
