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
	"reflect"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The states of the connection of other devices, as the settings show it.
const (
	webShown = iota
	webFailed
	webLoading
)

// settingsConnectionSection is how other devices reach the computer: whether they
// may connect, on which port, the pairing code for a phone, the lightweight mode,
// and quitting the computer's app. It is the web's card of the same name.
//
// Turning the access off, and another port, disconnect every device, this phone
// included, and every paired device must pair again to come back. So both ways of the
// switch, and a change of the port, ask first.
func (r *Root) settingsConnectionSection(k kit.Ctx) {
	port := newSettingsDraft()
	// What was chosen on the switches, which shows until the computer answers.
	letIn, light := ui.NewSignal(asked[bool]{}), ui.NewSignal(asked[bool]{})
	res := r.src.web.use(k, one{})
	web := res.SelectFunc(func(res *app.Resource[remote.WebState]) remote.WebState {
		web, _ := res.Value()
		return web
	}, func(a, b remote.WebState) bool { return reflect.DeepEqual(a, b) })
	loaded := func() bool {
		_, ok := res.Get().Value()
		return ok
	}
	followComputer(letIn, func() (bool, uint64, bool) { return web.Get().Remote, res.Get().Answer(), loaded() })
	followComputer(light, func() (bool, uint64, bool) { return web.Get().Lightweight, res.Get().Answer(), loaded() })
	ui.Watch(func() wanted[int] {
		_, loaded := res.Get().Value()
		return wanted[int]{key: web.Get().Port, on: loaded}
	}, func(now, _ wanted[int]) {
		if now.on {
			port.follow(strconv.Itoa(now.key))
		}
	})
	// A port that the computer refused is said under the field, which holds the computer's
	// again.
	ui.Watch(r.portRefused.Get, func(why, _ string) {
		if why != "" {
			port.revert(why)
			r.portRefused.Set("")
		}
	})
	state := func() int {
		res := res.Get()
		_, loaded := res.Value()
		switch {
		case !loaded && res.Phase() == app.Failed:
			return webFailed
		case !loaded:
			return webLoading
		}
		return webShown
	}
	ui.Column().Style(s.Gap(2)).Children(func() {
		kit.GroupHeader(k, msg("phoneConnectionsTitle"), nil)
		ui.DynamicOn(state, func(state int) {
			switch state {
			case webFailed:
				kit.Label(k, func() string { return noticeText(app.KindOf(res.Get().Err())) }, kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable())
			case webLoading:
				kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
			default:
				// The port, the pairing and the error grow in when the switch lets other devices in, and collapse out when it
				// does not, on a spring (kit.CollapseRows).
				kit.ListGroup(k, func() []kit.ListItemSpec {
					w := web.Get()
					items := []kit.ListItemSpec{r.settingsRemoteItem(k, web.Get, letIn)}
					if w.Remote {
						items = append(items, r.settingsPortItem(k, web.Get, port))
						switch {
						case w.Error != "":
							items = append(items, settingsErrorItem(k, func() string { return web.Get().Error }))
						case w.Listening:
							items = append(items, r.settingsPairItem(k))
						}
					}
					return append(items, r.settingsLightItem(k, web.Get, light), r.settingsQuitItem(k))
				}, kit.CollapseRows())
			}
		})
	})
}

// settingsRemoteItem is the switch that lets other devices connect. The whole row
// flips it, as the switch does.
func (r *Root) settingsRemoteItem(k kit.Ctx, web func() remote.WebState, choice *ui.Signal[asked[bool]]) kit.ListItemSpec {
	on := func() bool { return chosenValue(choice, web().Remote) }
	return kit.ListItemSpec{
		ID: "remote", Leading: settingsPulsingLeading(k, "otherDevices", on), Parts: kit.PulsingParts(k, on), Title: tr("settingsRemote"),
		OnClick: func() { r.settingsAskRemote(k, choice, web().Remote, !ui.Untrack(on)) },
		Trailing: func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{
					ID: "remote-switch", On: on(), Label: tr("settingsRemote"),
					OnChange: func(to bool) { r.settingsAskRemote(k, choice, web().Remote, to) },
				}
			})
		},
	}
}

// settingsAskRemote asks before other devices are let in, or kept out. Keeping them
// out disconnects this phone too, and every paired device must pair again to come
// back; the dialog says so, and the switch moves once the person agreed. current is
// what the computer says.
func (r *Root) settingsAskRemote(k kit.Ctx, choice *ui.Signal[asked[bool]], current, on bool) {
	put := func() {
		asking(choice, current, on)
		r.settingsPutWeb(remote.WebPatch{Remote: settingsBool(on)}, func(took uint64, err error) { answered(choice, took, err) })
	}
	if on {
		r.settingsConfirm(k, "set-remote-on", "otherDevices",
			msg("webRemoteConfirmTitle"), msg("webRemoteConfirmBody"), msg("webRemoteConfirmAction"), false, put)
		return
	}
	r.settingsConfirm(k, "set-remote-off", "otherDevices",
		msg("phoneSetRemoteOffTitle"), msg("phoneSetRemoteOffBody"), msg("phoneSetRemoteOffOk"), true,
		put)
}

// settingsPortItem is the port of the connection, which the row is the field of.
// The field is checked as the user types, and another port is asked about when the
// user presses Enter or leaves the field (see settingsAskPort). A port that the
// computer refused is said under the field, which holds the computer's.
func (r *Root) settingsPortItem(k kit.Ctx, web func() remote.WebState, port *settingsDraft) kit.ListItemSpec {
	env := k.Env
	commit := func(text string) {
		if value, ok := settingsParsePort(text); ok && value != web().Port {
			r.settingsAskPort(env, port, value)
		}
	}
	return kit.ListItemSpec{
		ID: "port", Name: tr("settingsWebPort"), Leading: settingsLeading(k, "options"),
		TitleWidget: func(func() kit.Color) {
			kit.TextField(k, func() kit.TextFieldSpec {
				errorText := port.problem.Get()
				if _, ok := settingsParsePort(port.text.Get()); !ok {
					errorText = tr("phoneSetPortRange")
				}
				return kit.TextFieldSpec{
					ID: "port-field", Label: tr("settingsWebPort"), Helper: tr("settingsWebPortHelp"), Error: errorText, Text: port.text,
					OnChange: func(string) { port.problem.Set("") }, OnSubmit: commit, OnBlur: commit,
					// A number, as the web interface's field of the port is: the keyboard of digits.
					Keyboard: ui.KeyboardNumber,
				}
			}).Style(s.Width(settingsFieldWidth), s.MaxWidth(s.Percent(100)))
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
			Icon: "options", TitleFunc: msg("webPortConfirmTitle", "port", strconv.Itoa(value)),
			Content: func() {
				kit.Label(c, msg("phoneSetPortBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Breakable(), kit.Centered())
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Danger: true, Label: tr("webPortConfirmAction"),
							OnClick: func() {
								closeDialog()
								r.settingsPutPort(value)
							},
						}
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
		why := portRefusal(value, err)
		r.later(func() { r.portRefused.Set(why) })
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
	return once("phoneSetPortRefused", "port", strconv.Itoa(port), "error", sdkErrorTextBy(once, err))
}

// settingsErrorItem says why other devices cannot connect, which message gives, in the
// colour of errors.
func settingsErrorItem(k kit.Ctx, message func() string) kit.ListItemSpec {
	text := func() string { return tr("webRemoteFailed", "reason", message()) }
	return kit.ListItemSpec{
		ID: "error", Name: text(), Leading: settingsLeading(k, "error"),
		TitleWidget: func(func() kit.Color) {
			kit.Label(k, text, kit.Type(kit.BodyLarge), k.Colors().Error, kit.Breakable())
		},
	}
}

// settingsPairItem opens the pairing code, which another phone reads to pair.
func (r *Root) settingsPairItem(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "pair", Leading: settingsLeading(k, "qrCode"), Title: tr("webPair"),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "pair-button", Kind: kit.TonalButton, Label: tr("webPairShow"),
					OnClick: func() { r.settingsOpenPairing(k) },
				}
			})
		},
	}
}

// settingsLightItem is the lightweight mode, which keeps the computer's app running
// after its window closes.
func (r *Root) settingsLightItem(k kit.Ctx, web func() remote.WebState, choice *ui.Signal[asked[bool]]) kit.ListItemSpec {
	lightNow := func() bool { return chosenValue(choice, web().Lightweight) }
	return kit.ListItemSpec{
		ID: "light", Title: tr("settingsLightweight"),
		Leading:  settingsPulsingLeading(k, "lightweight", lightNow),
		Parts:    kit.PulsingParts(k, lightNow),
		Subtitle: tr("phoneWebLightHelp"),
		Trailing: func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{
					ID: "light-switch", On: chosenValue(choice, web().Lightweight), Label: tr("settingsLightweight"),
					OnChange: func(on bool) {
						asking(choice, web().Lightweight, on)
						r.settingsPutWeb(remote.WebPatch{Lightweight: settingsBool(on)}, func(took uint64, err error) { answered(choice, took, err) })
					},
				}
			})
		},
	}
}

// settingsQuitItem quits the computer's app, after a confirmation, which says what it
// ends in the colour of errors. The row's own button is tonal, as the desktop's is.
func (r *Root) settingsQuitItem(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID: "quit", Leading: settingsLeading(k, "quit"), Title: tr("webQuit"),
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "quit-button", Kind: kit.TonalButton, Label: tr("webQuitAction"),
					OnClick: func() {
						r.settingsConfirm(k, "set-quit", "quit",
							msg("webQuitConfirmTitle"), msg("phoneWebQuitBody"), msg("webQuitAction"), true,
							func() { r.settingsQuit() })
					},
				}
			})
		},
	}
}

// settingsConfirm asks the user to confirm an action of the settings (see
// confirmDialog).
func (r *Root) settingsConfirm(k kit.Ctx, id, icon string, title, body, okLabel func() string, danger bool, ok func()) {
	r.confirmDialog(k.Env, id, icon, title, body, okLabel, danger, ok)
}

// confirmDialog asks the user to confirm an action, in a dialog with a cancel button
// and the action's own button. The action runs only for the second; a dangerous one is
// drawn in the colour of errors. The texts are functions, which the dialog follows in
// another language.
func (r *Root) confirmDialog(env *kit.Env, id, icon string, title, body, okLabel func() string, danger bool, ok func()) {
	r.showDialog(env, id, func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon: icon, IconError: danger, TitleFunc: title,
			Content: func() {
				kit.Label(c, body, kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Breakable(), kit.Centered())
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "confirm", Kind: kit.FilledButton, Danger: danger, Label: okLabel(),
							OnClick: func() {
								closeDialog()
								ok()
							},
						}
					})
				},
			},
		}
	})
}

// settingsPutWeb changes how other devices connect. The answer of the computer is the
// state of the connection from then on, so the switches show it; then, where it is not nil, tells, on the main thread, how
// the change ended, and the reading of the clock of the computer after it (see answered).
func (r *Root) settingsPutWeb(patch remote.WebPatch, then func(took uint64, err error)) {
	r.Do(func(ctx context.Context) error {
		_, err := r.service.PutWeb(ctx, patch)
		if then != nil {
			took := r.service.WebTook()
			r.later(func() { then(took, err) })
		}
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
