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

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// phoneGroup is the group of this phone in the settings: the computer it is paired
// with, with the button that disconnects, and the row that pairs a new link. The
// settings page calls it. Pairing a new link keeps the connection until the new
// pairing succeeds.
func (r *Root) phoneGroup(k kit.Ctx) {
	cs := k.Colors()
	address := r.service.Status().Server.Base
	if address == "" {
		address = emptyValue
	}
	ui.Column(k.Context).Gap(2).Children(func() {
		kit.GroupHeader(k, i18n.Text("phoneThisPhone"), nil)
		kit.ListGroup(k,
			kit.ListItemSpec{
				ID: "connected", Name: i18n.Text("phoneLead"), Leading: settingsLeading(k, "envLocal"), Title: i18n.Text("phoneLead"),
				SubtitleWidget: func(ui.Color) {
					kit.Label(k, address, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
				},
				Trailing: func() {
					kit.Button(k, kit.ButtonSpec{ID: "disconnect", Kind: kit.TonalButton, Label: i18n.Text("phoneOut"), OnClick: r.phoneDisconnectDialog})
				},
			},
			kit.ListItemSpec{
				ID: "pairNew", Leading: settingsLeading(k, "link"), Title: i18n.Text("phonePair"),
				Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
				OnClick:  func() { r.app.Push(app.Page{Kind: app.PagePair}) },
			},
		)
	})
}

// phoneDisconnectDialog asks the user to confirm the disconnection. Once confirmed, the
// phone forgets the computer and its session, and the pairing page shows.
func (r *Root) phoneDisconnectDialog() {
	r.showDialog(r.env, "phoneDisconnect", func(c kit.Ctx, close func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon:      "quit",
			IconError: true,
			Title:     i18n.Text("phoneOutTitle"),
			Content: func() {
				kit.Label(c, i18n.Text("phoneOutBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant)
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cancelDisconnect", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: close})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID:     "confirmDisconnect",
						Kind:   kit.FilledButton,
						Danger: true,
						Label:  i18n.Text("phoneOut"),
						OnClick: func() {
							close()
							// The link that the field holds was of the computer that is forgotten.
							r.linkText = ""
							r.Do(func(context.Context) error { return r.service.Disconnect() }, "")
						},
					})
				},
			},
		}
	})
}
