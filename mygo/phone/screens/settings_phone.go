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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// phoneGroup is the group of this phone in the settings: the computer it is paired
// with, with the button that disconnects, and the row that pairs a new link. The
// settings page calls it. Pairing a new link keeps the connection until the new
// pairing succeeds.
func (r *Root) phoneGroup(k kit.Ctx) {
	cs := k.Colors()
	address := func() string {
		if address := r.status.Get().Server.Base; address != "" {
			return address
		}
		return emptyValue
	}
	ui.Column().Style(s.Gap(2)).Children(func() {
		kit.GroupHeader(k, msg("phoneThisPhone"), nil)
		kit.ListGroup(k, func() []kit.ListItemSpec {
			return []kit.ListItemSpec{
				{
					ID: "connected", Name: tr("phoneLead"), Leading: settingsLeading(k, "envLocal"), Title: tr("phoneLead"),
					SubtitleWidget: func(func() kit.Color) {
						kit.Label(k, address, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable())
					},
					Trailing: func() {
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{ID: "disconnect", Kind: kit.TonalButton, Label: tr("phoneOut"), OnClick: r.phoneDisconnectDialog}
						})
					},
				},
				{
					ID: "pairNew", Leading: settingsLeading(k, "link"), Title: tr("phonePair"),
					Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) },
					OnClick:  func() { r.app.Push(app.Page{Kind: app.PagePair}) },
				},
			}
		})
	})
}

// phoneDisconnectDialog asks the user to confirm the disconnection. Once confirmed, the
// phone forgets the computer and its session, and the pairing page shows.
func (r *Root) phoneDisconnectDialog() {
	r.showDialog(r.env, "phoneDisconnect", func(c kit.Ctx, close func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon:      "quit",
			IconError: true,
			TitleFunc: msg("phoneOutTitle"),
			Content: func() {
				kit.Label(c, msg("phoneOutBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant)
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancelDisconnect", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:     "confirmDisconnect",
							Kind:   kit.FilledButton,
							Danger: true,
							Label:  tr("phoneOut"),
							OnClick: func() {
								close()
								// The link that the field holds was of the computer that is forgotten.
								r.linkText.Set("")
								r.Do(func(context.Context) error { return r.service.Disconnect() }, "")
							},
						}
					})
				},
			},
		}
	})
}
