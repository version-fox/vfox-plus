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
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairingScreen is the page of a phone that is not paired, the first screen of the
// app: the lead, the field of the pairing link, the three ways to get a link, and the
// button that connects. A computer that needs attention, and the last one, are
// explained above the field. The pairing is in pairForm.
func (r *Root) pairingScreen(k kit.Ctx) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		kit.PageHeader(k, msg("phoneThisPhone"), "", nil)
		r.pairForm(k)
	})
}

// The space in dp at each side of the pairing, and between the buttons of the ways to
// get a link.
const (
	pairMargin   = 16
	pairEntryGap = 8
	// pairGap is the space between the parts of the form.
	pairGap = 16
)

// The places of what the form holds in the order that it comes in (kit.Stagger): the cards of the status and of the last computer
// are the first two, and the others follow. The preview of the camera, which comes when it is asked for, has its own way in.
const (
	pairStatusIndex = iota
	pairLastIndex
	pairLeadIndex
	pairFieldIndex
	pairEntriesIndex
	pairButtonsIndex
)

// pairItem is a part of the form in a box of its own, which comes in on its turn (kit.Stagger): where the theme or the system
// asks for less motion it is in its place from the first frame. The box takes the width of the form, as what it holds did.
func pairItem(k kit.Ctx, index int, content func()) ui.Element {
	return kit.Stagger(k, ui.Column().Children(content), index)
}

// pairForm is the pairing: what the computer needs from the phone, the field of the
// link, the ways to get a link, the camera's preview while it is on, the button that
// connects, and how to pair. The page of the phone and the page of a new link both
// show it, each with its own reads.
func (r *Root) pairForm(k kit.Ctx) {
	reading := r.newPairReading(k)
	c := ui.Current()
	ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			// What the form holds comes in one after another, the first ones of it (kit.Stagger): the cards of the status and of the
			// last computer, which are there only where the phone must pair again, then the lead, the field, the ways to get a link
			// and the buttons, each in a box of its own that rises into its place.
			ui.Column().Style(s.Padding(0, pairMargin, pairMargin, pairMargin), s.Gap(pairGap)).Children(func() {
				r.pairStatusCard(k, reading, c)
				r.pairLastCard(k, reading, c)
				pairItem(k, pairLeadIndex, func() {
					kit.Label(k, msg("phonePairLead"), kit.Type(kit.BodyLarge), k.Colors().OnSurfaceVariant)
				})
				pairItem(k, pairFieldIndex, func() { r.pairLinkField(k, reading) })
				reading.entries = pairItem(k, pairEntriesIndex, func() { r.pairEntries(k, reading, c) })
				r.pairCameraPage(k, reading)
				pairItem(k, pairButtonsIndex, func() {
					ui.Column().Style(s.Gap(8)).Children(func() {
						r.pairLinkButton(k)
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID:      "howToPair",
								Kind:    kit.TextButton,
								Label:   tr("phonePairHow"),
								Icon:    "info",
								OnClick: r.pairHowDialog,
							}
						})
					})
				})
			})
		})
		// The code that was read flies over the form, from the preview of the camera to the field of the link.
		r.pairFlightLayer(k, reading)
	})
}

// pairLinkField is the field of the pairing link. It says why the text is not a link,
// or why a photo gave none, under itself.
func (r *Root) pairLinkField(k kit.Ctx, reading *pairReading) {
	// The note of a read is of the text that the field held then: it goes as that text changes, typed, pasted, or filled by a
	// picture or a deep link.
	ui.Watch(r.linkText.Get, func(string, string) { reading.note.Set("") })
	// The field is where the code that was read flies to (pairing_flight.go).
	reading.field = kit.TextField(k, func() kit.TextFieldSpec {
		message := pairLinkError(r.linkText.Get())
		if note := reading.note.Get(); message == "" && note != "" {
			message = tr(note)
		}
		return kit.TextFieldSpec{
			ID:          "link",
			Label:       tr("phonePairLinkLabel"),
			Hint:        addressHint,
			LeadingIcon: "link",
			Text:        r.linkText,
			Error:       message,
			Lines:       1,
			Keyboard:    ui.KeyboardURL,
			// The key of the keyboard connects, as the button does.
			OnSubmit: func(string) { r.pairConnectText(r.linkText.Peek()) },
		}
	})
}

// pairEntries are the three ways to get a pairing link: paste it from the clipboard,
// read the code with the camera, or read a picture of the code. They are side by side
// where their labels have the room, and one above the other otherwise, as on a narrow
// phone or with large text. A read that is running disables the two that read.
func (r *Root) pairEntries(k kit.Ctx, reading *pairReading, c *ui.Context) {
	entries := func() []kit.ButtonSpec {
		busy := reading.busy.Get()
		return []kit.ButtonSpec{
			{
				ID:    "paste",
				Kind:  kit.TonalButton,
				Label: tr("phonePairPaste"),
				Icon:  "copy",
				OnClick: func() {
					reading.note.Set(r.pairPasteClipboard(c))
				},
			},
			{
				ID:       "photo",
				Kind:     kit.TonalButton,
				Label:    tr("phonePairPhoto"),
				Icon:     "qrCode",
				Disabled: busy,
				OnClick:  func() { r.pairStartCamera(reading) },
			},
			{
				ID:       "picture",
				Kind:     kit.TonalButton,
				Label:    tr("phonePairPicture"),
				Icon:     "folder",
				Disabled: busy,
				OnClick:  func() { r.pairPickPicture(reading) },
			},
		}
	}
	// Side by side, each button is as wide as the others.
	size := c.Size()
	stacked := func() bool {
		all := entries()
		share := (size.Get().Width - 2*pairMargin - pairEntryGap*float32(len(all)-1)) / float32(len(all))
		return slices.ContainsFunc(all, func(entry kit.ButtonSpec) bool { return kit.ButtonWidth(k, entry) > share })
	}
	entry := func(i int) func() kit.ButtonSpec { return func() kit.ButtonSpec { return entries()[i] } }
	ui.DynamicOn(stacked, func(stacked bool) {
		if stacked {
			ui.Column().Style(s.Gap(pairEntryGap)).Children(func() {
				for i := range 3 {
					reading.entry(i, kit.Button(k, entry(i)))
				}
			})
			return
		}
		ui.Row().Style(s.Gap(pairEntryGap)).Children(func() {
			for i := range 3 {
				reading.entry(i, kit.Button(k, entry(i)).Style(s.Grow(1)))
			}
		})
	})
}

// The places of the ways to get a link: the one that opens the camera is the second.
const pairPhotoEntry = 1

// entry keeps the button of the way to get a link at index that is made, as the preview of the camera opens out of the one of the
// photo (pairOpening).
func (p *pairReading) entry(index int, button ui.Element) {
	if index == pairPhotoEntry {
		p.photo = button
	}
}

// pairStatus is what the card of the status of the computer says: the session that
// needs the person, and why.
type pairStatus struct {
	session app.Session
	// unreadable says that the session that the phone saved cannot be read (pairNeedsText).
	unreadable bool
}

// pairStatusCard says what the computer needs from the phone, when it needs something:
// the phone must pair again, because the computer does not accept it, or its
// certificate is not the one that was paired. Nothing is trusted automatically: the
// pairing below is the way to trust a computer again.
func (r *Root) pairStatusCard(k kit.Ctx, reading *pairReading, c *ui.Context) {
	cs := k.Colors()
	// Pair again takes the link on the clipboard, which the computer shows on its
	// pairing page, and asks to confirm it as any other link.
	pairAgain := func() {
		if key := r.pairPasteClipboard(c); key != "" {
			reading.note.Set(key)
			return
		}
		r.pairConnectText(r.linkText.Peek())
	}
	status := func() pairStatus {
		status := r.status.Get()
		switch status.Session {
		case app.NeedsPairing:
			return pairStatus{session: status.Session, unreadable: status.Cause != nil && app.KindOf(status.Cause) != app.KindUnpaired}
		case app.CertificateChanged:
			return pairStatus{session: status.Session}
		}
		return pairStatus{}
	}
	ui.DynamicOn(status, func(status pairStatus) {
		switch status.session {
		case app.NeedsPairing:
			pairItem(k, pairStatusIndex, func() {
				pairCard(k, "pairNeeds", "warning", msg("phonePairNeedsTitle"), func() string { return pairNeedsText(status.unreadable) },
					cs.SurfaceContainerHigh, cs.OnSurface, cs.OnSurfaceVariant, pairAgain)
			})
		case app.CertificateChanged:
			pairItem(k, pairStatusIndex, func() {
				pairCard(k, "pairCert", "certificate", msg("phonePairCertTitle"), func() string { return noticeText(app.KindCertificateChanged) },
					cs.ErrorContainer, cs.OnErrorContainer, cs.OnErrorContainer, pairAgain)
			})
		}
	})
}

// pairNeedsText says why the phone must pair again: the computer does not accept it any more, or, where the cause is no
// answer of the computer (unreadable), the session that the phone saved cannot be read, as on a phone that a backup of
// the app was restored to, which holds no key of the keystore of the phone that was backed up.
func pairNeedsText(unreadable bool) string {
	if unreadable {
		return tr("phonePairSessionUnreadable")
	}
	return noticeText(app.KindUnpaired)
}

// pairLastCard is the last computer, when the phone has one saved and must pair again:
// its address, and the button that connects with the link on the clipboard. The link
// is the one-time code of the computer, which is never saved, so connecting needs a
// new link; the confirmation of its fingerprint still comes first.
func (r *Root) pairLastCard(k kit.Ctx, reading *pairReading, c *ui.Context) {
	base := func() string { return r.status.Get().Server.Base }
	shown := func() bool {
		switch r.status.Get().Session {
		case app.NeedsPairing, app.CertificateChanged:
			return base() != ""
		}
		return false
	}
	ui.Show(shown, func() {
		cs := k.Colors()
		pairItem(k, pairLastIndex, func() {
			// A long press on the card copies the address, and the card takes the shape of a held one while the finger is down.
			r.holdToCopy(k, kit.Card(k, func() kit.CardSpec {
				return kit.CardSpec{
					ID:      "lastComputer",
					Color:   cs.SurfaceContainerHigh,
					Radius:  16,
					Content: cs.OnSurface,
					Name:    tr("phonePairLastComputer"),
					Children: func() {
						ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
							kit.Label(k, msg("phonePairLastComputer"), kit.Type(kit.TitleMedium), cs.OnSurface)
							// The long press is for a finger that knows it; the button says that the address can be copied, to a
							// person who does not, and to one who cannot hold (assistive technology reaches it by its name).
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								kit.Label(k, base, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable()).
									Style(s.Grow(1), s.Shrink(1), s.MinWidth(0))
								kit.IconButton(k, func() kit.IconButtonSpec {
									return kit.IconButtonSpec{
										ID: "copyLastComputer", Icon: "copy", Tooltip: tr("actionCopy"),
										OnClick: func() { r.copied(ui.Untrack(base)) },
									}
								})
							})
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{
									ID:    "reconnect",
									Kind:  kit.TonalButton,
									Label: tr("phoneConnect"),
									Icon:  "link",
									OnClick: func() {
										if key := r.pairPasteClipboard(c); key != "" {
											reading.note.Set(key)
											return
										}
										r.pairConnectText(r.linkText.Peek())
									},
								}
							})
						})
					},
				}
			}), func() string { return ui.Untrack(base) })
		})
	})
}

// pairLinkButton is the button that connects with the link in the field. It stays
// disabled until the field holds a pairing link.
func (r *Root) pairLinkButton(k kit.Ctx) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID:       "connect",
			Kind:     kit.FilledButton,
			Label:    tr("phoneConnect"),
			Icon:     "link",
			Disabled: !pairFieldHoldsLink(r.linkText.Get()),
			OnClick:  func() { r.pairConnectText(r.linkText.Peek()) },
		}
	})
}

// pairHowDialog explains how to get a pairing link from the computer, and what to
// compare before trusting it.
func (r *Root) pairHowDialog() {
	r.env.ShowDialog("pairHow", func(c kit.Ctx, close func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon:      "info",
			TitleFunc: msg("phonePairHowTitle"),
			Content: func() {
				kit.Label(c, msg("phonePairHowBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant)
			},
			Actions: []func(){pairCloseAction(c, close)},
		}
	})
}

// pairCard is a card that says one message, with an icon and a title, in the colours it
// is given, and the button that acts on it: pair again, when action is not nil.
func pairCard(k kit.Ctx, id, icon string, title, body func() string, background, foreground, text kit.Color, action func()) {
	kit.Card(k, func() kit.CardSpec {
		return kit.CardSpec{ID: id, Color: background, Radius: 16, Content: foreground, Name: title(), Children: func() {
			ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(12)).Children(func() {
					kit.Icon(k, icon, 24, foreground, 0)
					kit.Label(k, title, kit.Type(kit.TitleMedium), foreground)
				})
				kit.Label(k, body, kit.Type(kit.BodyMedium), text)
				if action != nil {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:      "pairAgain",
							Kind:    kit.TonalButton,
							Label:   tr("phonePairAgain"),
							Icon:    "copy",
							OnClick: action,
						}
					})
				}
			})
		}}
	})
}
