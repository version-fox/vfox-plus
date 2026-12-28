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
	"fmt"
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/phone/store"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairConfirmID is the id of the dialog that asks the user to trust the fingerprint of
// the computer. It is open once at a time.
const pairConfirmID = "pairConfirm"

// pairFlow is one pairing, from the tap on Trust and pair to its outcome. The dialog
// keeps it while it is open: what the call ends with is posted to the main thread, where
// the dialog follows it.
type pairFlow struct {
	// busy is the call in progress.
	busy *ui.Signal[bool]
	// paired is set when the call paired the phone; the dialog then closes.
	paired *ui.Signal[bool]
	// failure is the kind of the error that the call ended with, KindNone for none.
	failure *ui.Signal[app.Kind]
	// reason is what the error says that the words of the kind do not (pairFailureDetail).
	reason *ui.Signal[string]
	// asked is how many times the dialog had been asked for as the call was made (Root.pairAsked): asked for again since, as a
	// deep link does while the dialog is open, it asks about the link of the field anew, whatever the call ended with.
	asked int
}

// newPairFlow returns a pairing that has not begun.
func newPairFlow() *pairFlow {
	return &pairFlow{busy: ui.NewSignal(false), paired: ui.NewSignal(false), failure: ui.NewSignal(app.KindNone), reason: ui.NewSignal("")}
}

// begin marks the call as running.
func (f *pairFlow) begin() {
	f.busy.Set(true)
	f.failure.Set(app.KindNone)
	f.reason.Set("")
}

// end records the error that the call ended with, nil for a call that paired the phone.
func (f *pairFlow) end(err error) {
	f.busy.Set(false)
	if err == nil {
		f.paired.Set(true)
		return
	}
	f.failure.Set(app.KindOf(err))
	f.reason.Set(pairFailureDetail(app.KindOf(err), err))
}

// state returns what the call is doing, and how it ended, which a binding follows.
func (f *pairFlow) state() (bool, bool, app.Kind) {
	return f.busy.Get(), f.paired.Get(), f.failure.Get()
}

// pairOpenConfirm opens the dialog that asks the user to trust the fingerprint of the
// computer that the field names. The dialog probes the computer and shows its
// fingerprint; it pairs only when the user taps Trust and pair. The pairing page, a
// deep link and a picture all open it, and none of them pairs by itself. Each opening
// probes the computer anew: a computer that did not answer, because the network was not
// up yet, is tried again when the user opens the dialog with the same link. Where the
// dialog is open already, as after a pairing that failed, it asks about the link of the
// field anew.
func (r *Root) pairOpenConfirm() {
	r.service.ForgetProbe()
	r.src.probe.sync()
	r.pairAsked.Set(r.pairAsked.Peek() + 1)
	r.env.ShowDialog(pairConfirmID, func(c kit.Ctx, close func()) kit.DialogSpec {
		return r.pairConfirmSpec(c, close, newPairFlow())
	})
}

// The phases of the dialog that asks the user to trust a computer.
const (
	// pairProbing waits for the certificate of the computer, and pairReady shows its
	// fingerprint.
	pairProbing = iota
	pairReady
	// pairPairing waits for the pairing, which pairPaired made (the dialog draws a check, and closes), and which the app's
	// going to the background cancelled in pairCancelled.
	pairPairing
	pairPaired
	pairCancelled
	// pairFailed is a pairing that failed, pairBadLink a field that holds no link, and
	// pairProbeFailed a computer whose certificate could not be read.
	pairFailed
	pairBadLink
	pairProbeFailed
)

// pairConfirmSpec makes the dialog for the link in the field, which follows the probe
// and the call: its icon, its content and its buttons change with them.
func (r *Root) pairConfirmSpec(c kit.Ctx, close func(), flow *pairFlow) kit.DialogSpec {
	link := func() (pairing.Link, error) { return pairing.ParseLink(r.linkText.Get()) }
	// state is what the call of the dialog does, and how it ended: nothing of how it ended where the dialog was asked for
	// again since, which asks about the link anew.
	state := func() (bool, bool, app.Kind) {
		busy, paired, failure := flow.state()
		if asked := r.pairAsked.Get(); !busy && asked != flow.asked {
			failure = app.KindNone
		}
		return busy, paired, failure
	}
	// The probe of the link, which is read while the dialog has not paired: the first read
	// starts it, and the reads of the same link share it.
	probe := r.src.probe.followIf(c, func() (pairing.Link, bool) {
		busy, paired, failure := state()
		link, err := link()
		return link, err == nil && !busy && !paired && failure == app.KindNone
	})
	phase := ui.NewMemo(func() int {
		busy, paired, failure := state()
		switch {
		case paired:
			return pairPaired
		case failure == app.KindCanceled:
			return pairCancelled
		case busy:
			return pairPairing
		case failure != app.KindNone:
			return pairFailed
		}
		if _, err := link(); err != nil {
			return pairBadLink
		}
		switch probe().Phase() {
		case app.Ready:
			return pairReady
		case app.Failed:
			return pairProbeFailed
		}
		return pairProbing
	})
	// whenPaired is the dialog of a phone that paired: pairTrust has the overview show the computer, and the dialog draws its check
	// (pairCheck) over it, and closes a moment after, where the theme moves anything and no other link is waiting. A link that came
	// while the phone paired is asked about once the dialog is gone, which is at once, for the check is of the link that was paired.
	ui.Watch(phase.Get, func(phase, _ int) {
		switch phase {
		case pairPaired:
			if again := r.pairAsked.Peek() != flow.asked; again || still(c) {
				close()
				if again {
					r.later(r.pairOpenConfirm)
				}
			}
		case pairCancelled:
			// The app went to the background during the call. The call is not an error.
			close()
		}
	})
	failed := func(phase int) bool { return phase == pairFailed || phase == pairBadLink || phase == pairProbeFailed }
	candidate := func() app.Candidate {
		candidate, _ := probe().Value()
		return candidate
	}
	return kit.DialogSpec{
		TitleFunc: msg("phonePairConfirmTitle"),
		Live: func() kit.DialogLive {
			p := phase.Get()
			live := kit.DialogLive{Icon: "certificate", NoActions: p == pairPairing || p == pairPaired || p == pairCancelled}
			if failed(p) {
				live.Icon, live.IconError = "error", true
			}
			return live
		},
		Content: func() {
			ui.DynamicOn(phase.Get, func(p int) {
				switch p {
				case pairPairing:
					pairBusyContent(c)
				case pairFailed:
					failure := flow.failure.Peek()
					pairFailureContent(c, func() string { return noticeText(failure) }, flow.reason.Get)
				case pairBadLink:
					_, err := pairing.ParseLink(r.linkText.Peek())
					pairTextContent(c, func() string { return noticeText(app.KindOf(err)) }, c.Colors().Error)
				case pairProbeFailed:
					kind := app.KindOf(ui.Untrack(probe).Err())
					pairFailureContent(c, func() string { return noticeText(kind) }, func() string {
						err := probe().Err()
						return pairFailureDetail(app.KindOf(err), err)
					})
				case pairProbing:
					pairBusyContent(c, msg("phonePairProbing"))
				case pairReady:
					r.pairFingerprint(c, ui.Untrack(candidate))
				case pairPaired:
					// The check closes the dialog; where nothing is drawn, the dialog closed already.
					if !still(c) {
						pairCheck(c, close)
					}
				}
			})
		},
		Actions: []func(){func() {
			ui.DynamicOn(phase.Get, func(p int) {
				switch p {
				case pairReady:
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "pairCancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:      "trustAndPair",
							Kind:    kit.FilledButton,
							Label:   tr("phoneTrustAndPair"),
							Icon:    "verified",
							OnClick: func() { r.pairTrust(candidate(), flow) },
						}
					})
				case pairFailed:
					pairCloseAction(c, close)()
					if flow.failure.Peek() == app.KindCertificateChanged {
						window := ui.Current()
						kit.Button(c, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID:    "pairAgain",
								Kind:  kit.FilledButton,
								Label: tr("phonePairAgain"),
								Icon:  "copy",
								OnClick: func() {
									if key := r.pairPasteClipboard(window); key != "" {
										c.Env.ShowSnackbar(kit.Snack{Text: once(key)})
										return
									}
									// What is no link is said by the field, under the dialog; a link is confirmed in it.
									if !pairFieldHoldsLink(r.linkText.Peek()) {
										close()
										return
									}
									r.pairConnectText(r.linkText.Peek())
								},
							}
						})
					}
				case pairBadLink, pairProbeFailed, pairProbing:
					pairCloseAction(c, close)()
				}
			})
		}},
	}
}

// pairFingerprint is what the dialog has the person compare before trusting the
// computer of candidate. The address of the link is what the phone is about to connect
// to, which the link says and the fingerprint does not: a link from a page or a
// message may name any computer.
func (r *Root) pairFingerprint(c kit.Ctx, candidate app.Candidate) {
	cs := c.Colors()
	address := candidate.Link.Base.Host
	warning := func() string { return pairWarning(r.status.Get().Server, candidate) }
	ui.Column().Style(s.Gap(12)).Children(func() {
		kit.Label(c, msg("phonePairConfirmBody"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
		pairDetail(c, msg("phonePairAddress"), address)
		pairDetail(c, msg("phonePairFingerprint"), candidate.Fingerprint)
		ui.Show(func() bool { return warning() != "" }, func() {
			kit.Label(c, warning, kit.Type(kit.BodyMedium), cs.Error, kit.Breakable())
		})
	})
}

// pairDetail is a value that the dialog has the person compare, under its name: the address that the phone
// connects to, or the fingerprint of the certificate that it found there.
func pairDetail(c kit.Ctx, name func() string, value string) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		kit.Label(c, name, kit.Type(kit.LabelMedium), c.Colors().OnSurfaceVariant)
		kit.Label(c, value, kit.Type(kit.TitleSmall), c.Colors().OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
	})
}

// pairWarning is what the dialog warns of in red, or "" for nothing, by comparing the computer of the
// link with the one that the phone is paired with, which is the saved one: that this is another computer,
// which pairing replaces, and, where it is the same computer, that its certificate is not the one paired
// before. Another computer has another certificate, so that is not said of it. A phone that is paired with
// none has nothing to compare with.
func pairWarning(saved store.Record, candidate app.Candidate) string {
	if saved.Base == "" {
		return ""
	}
	if addressHost(saved.Base) != strings.ToLower(candidate.Link.Base.Hostname()) {
		address := saved.Base
		if u, err := url.Parse(saved.Base); err == nil && u.Host != "" {
			address = u.Host
		}
		return tr("phonePairOtherComputer", "address", address)
	}
	// A fingerprint that was compared warns only for a certificate that was pinned: a computer that the
	// roots of the system vouch for renews its own.
	if saved.Certificate != "" && saved.Fingerprint != candidate.Fingerprint {
		return tr("phonePairCertDiffers")
	}
	return ""
}

// addressHost is the name of the host of an address such as https://host:port, in lower case, as names of hosts
// are the same in any case, and without its port: a computer that is paired again on another port is the
// same computer. It is "" for an address that names none.
func addressHost(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// pairTrust pairs the phone with the computer of candidate, in the background, and
// records how the call ended in flow: the dialog shows it, and closes once the phone is
// paired. The fingerprint that the user compared is the one the pairing pins.
func (r *Root) pairTrust(candidate app.Candidate, flow *pairFlow) {
	flow.asked = r.pairAsked.Peek()
	flow.begin()
	r.Do(func(ctx context.Context) error {
		err := r.service.Pair(ctx, candidate)
		if err == nil {
			fmt.Printf("vfoxplus: paired host=%s fingerprint=%s\n", candidate.Link.Base.Hostname(), candidate.Fingerprint)
		}
		r.later(func() {
			flow.end(err)
			if err != nil {
				return
			}
			// The phone is paired, whether or not the dialog that did it is still open, as the key back closes it while it
			// waits: the overview shows the computer, above any page. The link of the field was used, and works once: the
			// next pairing starts from an empty field, unless another link came meanwhile.
			if r.pairAsked.Peek() == flow.asked {
				r.linkText.Set("")
			}
			r.app.SelectTab(app.TabOverview)
		})
		return nil
	}, "")
}

// pairBusyContent is the content of the dialog while it waits: a progress indicator,
// and the text beside it (the pairing's by default).
func pairBusyContent(c kit.Ctx, text ...func() string) {
	label := msg("phonePairPairing")
	if len(text) > 0 {
		label = text[0]
	}
	ui.Column().Style(s.Gap(12)).Children(func() {
		kit.LoadingIndicator(c, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "pairBusy", Size: 40, Label: label()} })
		kit.Label(c, label, kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant, kit.Lines(2))
	})
}

// pairTextContent is the content of the dialog that says one message, in colour.
func pairTextContent(c kit.Ctx, text func() string, colour kit.Color) {
	kit.Label(c, text, kit.Type(kit.BodyMedium), colour)
}

// pairDetailRunes is the most of the text of an error that a dialog shows.
const pairDetailRunes = 300

// pairFailureDetail is the reason of a failure that the words of the app do not say: why a
// computer did not answer (refused, timed out, no route), or what is wrong with its certificate.
// It is the text of the error, which names the address of the computer and never the token of a
// pairing link, cut to what a dialog holds. The other kinds say all there is in their words.
func pairFailureDetail(kind app.Kind, err error) string {
	switch kind {
	case app.KindUnreachable, app.KindCertificateChanged, app.KindOther:
	default:
		return ""
	}
	if err == nil {
		return ""
	}
	runes := []rune(err.Error())
	if len(runes) > pairDetailRunes {
		runes = append(runes[:pairDetailRunes], '…')
	}
	return string(runes)
}

// pairFailureContent is the content of the dialog that says that a pairing failed: the message in
// the words of the app, in the colour of an error, and under it the reason, which detail gives, in
// a smaller text that the user can select and send to whoever helps.
func pairFailureContent(c kit.Ctx, message, detail func() string) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.Label(c, message, kit.Type(kit.BodyMedium), c.Colors().Error)
		ui.Show(func() bool { return detail() != "" }, func() {
			kit.Label(c, detail, kit.Type(kit.BodySmall), c.Colors().OnSurfaceVariant, kit.Breakable(), kit.Selectable())
		})
	})
}

// pairCloseAction is the button that closes a dialog.
func pairCloseAction(c kit.Ctx, close func()) func() {
	return func() {
		kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{ID: "pairClose", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
		})
	}
}
