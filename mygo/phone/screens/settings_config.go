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

import (
	"context"
	"reflect"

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

// settingsConfigSection is vfox's configuration: each key with its value, and a menu
// of the key that changes its value or resets it. The keys are the ones the computer
// has; a key that is not set shows an empty value.
func (r *Root) settingsConfigSection(k kit.Ctx) {
	cs := k.Colors()
	res := r.src.inventory.use(k, one{})
	config := ui.NewMemoFunc(func() remote.Section[[]remote.ConfigEntry] {
		inventory, _ := res.Get().Value()
		return inventory.Config
	}, func(a, b remote.Section[[]remote.ConfigEntry]) bool { return reflect.DeepEqual(a, b) })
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
					for _, entry := range entries() {
						now := itemOf(entries, func(e remote.ConfigEntry) string { return e.Key }, entry.Key)
						items = append(items, r.settingsConfigItem(k, entry, now))
					}
					return items
				})
			}
		})
	})
}

// emptyValue is what a value that is empty shows, which is not translated.
const emptyValue = "—"

// settingsConfigItem is one key of the configuration: entry as a binding makes the item,
// and now as it is, which the menu of the item follows.
func (r *Root) settingsConfigItem(k kit.Ctx, entry remote.ConfigEntry, now func() remote.ConfigEntry) kit.ListItemSpec {
	cs := k.Colors()
	key, value := entry.Key, entry.Value
	subtitle := value
	if value == "" {
		subtitle = emptyValue
	}
	lines := 2
	if entry.List {
		subtitle += "\n" + tr("configListReadOnly")
		lines = 4
	}
	return kit.ListItemSpec{
		ID: key, Name: key,
		TitleWidget: func(func() kit.Color) {
			kit.Label(k, key, kit.Type(kit.BodyLarge), cs.OnSurface, kit.Monospace(), kit.Breakable())
		},
		Subtitle: subtitle, SubtitleLines: lines,
		Trailing: func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				entry := now()
				// vfox cannot set a list with `vfox config`: it is reset only.
				menu := []kit.MenuItem{
					{Label: tr("phoneConfigEdit"), Icon: "vfoxConfig", OnClick: func() { r.settingsEditConfig(k, entry.Key, entry.Value) }},
					{Label: tr("phoneReset"), Icon: "legacyFiles", Danger: true, OnClick: func() { r.settingsResetConfig(entry.Key) }},
				}
				if entry.List {
					menu = menu[1:]
				}
				return kit.IconButtonSpec{ID: "more", Icon: "more", Tooltip: tr("phoneActions"), Menu: menu}
			})
		},
	}
}

// settingsEditConfig opens the dialog that changes the value of a key. The field starts
// with the value the key has; an empty value is a value that is saved as it is.
func (r *Root) settingsEditConfig(k kit.Ctx, key, value string) {
	r.showDialog(k.Env, "set-config-edit", func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		draft := ui.NewSignal(value)
		call := newDialogCall()
		call.close = closeDialog
		call.ok = func() { c.Env.ShowSnackbar(kit.Snack{Text: once("settingsSaved")}) }
		save := func() {
			text := draft.Peek()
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

// settingsResetConfig takes a key back to its default.
func (r *Root) settingsResetConfig(key string) {
	r.Do(func(ctx context.Context) error {
		return r.service.DeleteConfig(ctx, key)
	}, "")
}
