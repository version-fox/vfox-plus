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
	"errors"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// settingsConnectionSection is how other devices reach the computer: whether they
// may connect, on which port, the pairing code for a phone, the lightweight mode,
// and quitting the computer's app. It is the web's card of the same name.
//
// Turning the access off, and another port, disconnect every device, this phone
// included, and every paired device must pair again to come back. So both ways of the
// switch, and a change of the port, ask first.
func (r *Root) settingsConnectionSection(k kit.Ctx) {
	section := ui.Column(k.Context).Gap(2)
	port := ui.Local(section, "port", func() settingsDraft { return settingsDraft{} })
	res := r.service.Web()
	web, loaded := res.Value()
	if loaded {
		port.follow(strconv.Itoa(web.Port))
	}
	section.Children(func() {
		kit.GroupHeader(k, i18n.Text("phoneConnectionsTitle"), nil)
		switch {
		case !loaded && res.Phase() == app.Failed:
			kit.Label(k, noticeText(app.KindOf(res.Err())), kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable())
		case !loaded:
			kit.Label(k, i18n.Text("loading"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
		default:
			items := []kit.ListItemSpec{r.settingsRemoteItem(k, web)}
			if web.Remote {
				items = append(items, r.settingsPortItem(k, web, port))
				switch {
				case web.Error != "":
					items = append(items, settingsErrorItem(k, web.Error))
				case web.Listening:
					items = append(items, r.settingsPairItem(k))
				}
			}
			items = append(items, r.settingsLightItem(k, web), r.settingsQuitItem(k))
			kit.ListGroup(k, items...)
		}
	})
}

// settingsRemoteItem is the switch that lets other devices connect. The whole row
// flips it, as the switch does.
func (r *Root) settingsRemoteItem(k kit.Ctx, web remote.WebState) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "remote", Leading: settingsLeading(k, "otherDevices"), Title: i18n.Text("settingsRemote"),
		OnClick: func() { r.settingsAskRemote(k, !web.Remote) },
		Trailing: func() {
			kit.Switch(k, kit.SwitchSpec{
				ID: "remote-switch", On: web.Remote, Label: i18n.Text("settingsRemote"),
				OnChange: func(on bool) { r.settingsAskRemote(k, on) },
			})
		},
	}
}

// settingsAskRemote asks before other devices are let in, or kept out. Keeping them
// out disconnects this phone too, and every paired device must pair again to come
// back; the dialog says so, and the switch changes only when the computer answers.
func (r *Root) settingsAskRemote(k kit.Ctx, on bool) {
	if on {
		r.settingsConfirm(k, "set-remote-on", "otherDevices",
			i18n.Text("webRemoteConfirmTitle"), i18n.Text("webRemoteConfirmBody"), i18n.Text("webRemoteConfirmAction"), false,
			func() { r.settingsPutWeb(remote.WebPatch{Remote: settingsBool(true)}) })
		return
	}
	r.settingsConfirm(k, "set-remote-off", "otherDevices",
		i18n.Text("phoneSetRemoteOffTitle"), i18n.Text("phoneSetRemoteOffBody"), i18n.Text("phoneSetRemoteOffOk"), true,
		func() { r.settingsPutWeb(remote.WebPatch{Remote: settingsBool(false)}) })
}

// settingsPortItem is the port of the connection, which the row is the field of.
// The field is checked as the user types, and another port is asked about when the
// user presses Enter or leaves the field (see settingsAskPort). A port that the
// computer refused is said under the field, which holds the computer's.
func (r *Root) settingsPortItem(k kit.Ctx, web remote.WebState, port *settingsDraft) kit.ListItemSpec {
	if why := r.takePortRefusal(); why != "" {
		port.revert(why)
	}
	errorText := port.problem
	if _, ok := settingsParsePort(port.text); !ok {
		errorText = i18n.Text("phoneSetPortRange")
	}
	env := k.Env
	commit := func(text string) {
		if value, ok := settingsParsePort(text); ok && value != web.Port {
			r.settingsAskPort(env, port, value)
		}
	}
	return kit.ListItemSpec{
		ID: "port", Name: i18n.Text("settingsWebPort"), Leading: settingsLeading(k, "options"),
		TitleWidget: func(ui.Color) {
			kit.TextField(k, kit.TextFieldSpec{
				ID: "port-field", Label: i18n.Text("settingsWebPort"), Helper: i18n.Text("settingsWebPortHelp"), Error: errorText, Text: &port.text,
				OnChange: func(string) { port.problem = "" }, OnSubmit: commit, OnBlur: commit,
				// A number, as the web interface's field of the port is: the keyboard of digits.
				Keyboard: ui.KeyboardNumber,
			}).Width(settingsFieldWidth).MaxWidthPercent(100)
		},
	}
}

// settingsFieldWidth is the width in dp of a field that is a row of the settings, where
// the row has the room for it.
const settingsFieldWidth = 480

// settingsAskPort asks before the port of other devices becomes value. The computer
// then ends every connection and session, this phone's too, so that every paired
// device must pair again. The field holds the computer's port again once the
// question is answered, either way, so that it asks once.
func (r *Root) settingsAskPort(env *kit.Env, port *settingsDraft, value int) {
	r.showDialog(env, "set-port", func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon: "options", Title: i18n.Text("webPortConfirmTitle", "port", strconv.Itoa(value)),
			Content: func() {
				kit.Label(c, i18n.Text("phoneSetPortBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Breakable(), kit.Centered())
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: closeDialog})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID: "confirm", Kind: kit.FilledButton, Danger: true, Label: i18n.Text("webPortConfirmAction"),
						OnClick: func() {
							closeDialog()
							r.settingsPutPort(value)
						},
					})
				},
			},
			OnClose: func() { port.revert("") },
		}
	})
}

// settingsPutPort changes the port of other devices. A port that the computer cannot
// use, which it answers with 409 and keeps its own, is said under the field.
func (r *Root) settingsPutPort(value int) {
	at := r.service.Place()
	r.Do(func(ctx context.Context) error {
		_, err := r.service.PutWeb(ctx, remote.WebPatch{Port: &value})
		if !errors.Is(err, remote.ErrConflict) || r.service.Place() != at {
			return err
		}
		r.mu.Lock()
		r.portRefused = portRefusal(value, err)
		r.mu.Unlock()
		r.invalidate()
		return nil
	}, "")
}

// portRefusal says why the computer would not take the port, under the field of the port: in the words of
// the app where the computer gives the code of its refusal, which says the port and that nothing was
// changed, and otherwise with its own message after the port.
func portRefusal(port int, err error) string {
	var api *remote.APIError
	if errors.As(err, &api) {
		if text, said := i18n.Refusal(api.Code, api.Params); said {
			return text
		}
	}
	// A port is a name, which is not written as a number of the language (9,000).
	return i18n.Text("phoneSetPortRefused", "port", strconv.Itoa(port), "error", sdkErrorText(err))
}

// takePortRefusal returns why the computer refused a port, once, or "".
func (r *Root) takePortRefusal() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	why := r.portRefused
	r.portRefused = ""
	return why
}

// settingsErrorItem says why other devices cannot connect, in the colour of errors.
func settingsErrorItem(k kit.Ctx, message string) kit.ListItemSpec {
	text := i18n.Text("webRemoteFailed", "reason", message)
	return kit.ListItemSpec{
		ID: "error", Name: text, Leading: settingsLeading(k, "error"),
		TitleWidget: func(ui.Color) {
			kit.Label(k, text, kit.Type(kit.BodyLarge), k.Colors().Error, kit.Breakable())
		},
	}
}

// settingsPairItem opens the pairing code, which another phone reads to pair.
func (r *Root) settingsPairItem(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "pair", Leading: settingsLeading(k, "qrCode"), Title: i18n.Text("webPair"),
		Trailing: func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "pair-button", Kind: kit.TonalButton, Label: i18n.Text("webPairShow"),
				OnClick: func() { r.settingsOpenPairing(k) },
			})
		},
	}
}

// settingsLightItem is the lightweight mode, which keeps the computer's app running
// after its window closes.
func (r *Root) settingsLightItem(k kit.Ctx, web remote.WebState) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "light", Leading: settingsLeading(k, "lightweight"), Title: i18n.Text("settingsLightweight"),
		Subtitle: i18n.Text("phoneWebLightHelp"),
		Trailing: func() {
			kit.Switch(k, kit.SwitchSpec{
				ID: "light-switch", On: web.Lightweight, Label: i18n.Text("settingsLightweight"),
				OnChange: func(on bool) { r.settingsPutWeb(remote.WebPatch{Lightweight: settingsBool(on)}) },
			})
		},
	}
}

// settingsQuitItem quits the computer's app, after a confirmation, which says what it
// ends in the colour of errors. The row's own button is tonal, as the desktop's is.
func (r *Root) settingsQuitItem(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "quit", Leading: settingsLeading(k, "quit"), Title: i18n.Text("webQuit"),
		Trailing: func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "quit-button", Kind: kit.TonalButton, Label: i18n.Text("webQuitAction"),
				OnClick: func() {
					r.settingsConfirm(k, "set-quit", "quit",
						i18n.Text("webQuitConfirmTitle"), i18n.Text("phoneWebQuitBody"), i18n.Text("webQuitAction"), true,
						func() { r.settingsQuit() })
				},
			})
		},
	}
}

// settingsConfirm asks the user to confirm an action of the settings (see
// confirmDialog).
func (r *Root) settingsConfirm(k kit.Ctx, id, icon, title, body, okLabel string, danger bool, ok func()) {
	r.confirmDialog(k.Env, id, icon, title, body, okLabel, danger, ok)
}

// confirmDialog asks the user to confirm an action, in a dialog with a cancel button
// and the action's own button. The action runs only for the second; a dangerous one is
// drawn in the colour of errors.
func (r *Root) confirmDialog(env *kit.Env, id, icon, title, body, okLabel string, danger bool, ok func()) {
	r.showDialog(env, id, func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon: icon, IconError: danger, Title: title,
			Content: func() {
				kit.Label(c, body, kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Breakable(), kit.Centered())
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: closeDialog})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID: "confirm", Kind: kit.FilledButton, Danger: danger, Label: okLabel,
						OnClick: func() {
							closeDialog()
							ok()
						},
					})
				},
			},
		}
	})
}

// settingsPutWeb changes how other devices connect. The answer of the computer is the
// state of the connection from then on, so the switches show it.
func (r *Root) settingsPutWeb(patch remote.WebPatch) {
	r.Do(func(ctx context.Context) error {
		_, err := r.service.PutWeb(ctx, patch)
		return err
	}, "")
}

// settingsQuit asks the computer to quit its app.
func (r *Root) settingsQuit() {
	r.Do(func(ctx context.Context) error {
		return r.service.Quit(ctx)
	}, "phoneWebQuitting")
}

// settingsBool is a pointer to v, for the fields of a patch that are set only when
// they are given.
func settingsBool(v bool) *bool {
	return &v
}
