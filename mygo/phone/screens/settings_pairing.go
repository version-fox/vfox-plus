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
	"reflect"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The size of the pairing dialog and of its code, in dp.
const (
	settingsPairingWidth = 440
	settingsPairingSize  = 240
)

// pairingLifetime is how long a pairing link of the computer works (pair.DefaultTokenTTL), counted from when the phone got it.
const pairingLifetime = 5 * time.Minute

// The colours of a code. A scanner reads the contrast and not the colours, and a
// code in the colours of the theme would be inverted in the dark theme, which some
// scanners do not read; so a code is dark on light whatever the theme is.
var (
	settingsQRDark  = s.RGB(0, 0, 0)
	settingsQRLight = s.RGB(255, 255, 255)
)

// settingsPairing is the state of the pairing dialog: the address the link names,
// and the link and its code once the computer has made them. The computer answers on
// a goroutine of its own, which posts the answer to the main thread, where the state
// is read and written; gen counts the requests, so that an answer to an address that
// was replaced is dropped.
type settingsPairing struct {
	gen  int
	host *ui.Signal[string]
	// answer is the last answer of the computer, and pending says that a request waits
	// for its own.
	answer  *ui.Signal[settingsPairingAnswer]
	pending *ui.Signal[bool]
	// cancelled says that the app's going to the background cancelled the request that pending waits for: the dialog asks
	// again as the app comes back (Root.resumed). closed says that the dialog is gone, and nothing is asked for then.
	cancelled, closed bool
}

// settingsPairingAnswer is what the computer answered for an address: the link and its
// code, which work until expires, or why it made none.
type settingsPairingAnswer struct {
	code    remote.PairingCode
	matrix  [][]bool
	expires time.Time
	err     error
}

// settingsOpenPairing opens the dialog with a pairing link for the likeliest address
// of the computer, and asks the computer for it.
func (r *Root) settingsOpenPairing(k kit.Ctx) {
	web, _ := r.service.Web().Value()
	st := &settingsPairing{
		host: ui.NewSignal(""), pending: ui.NewSignal(false),
		answer: ui.NewSignalFunc(settingsPairingAnswer{}, func(a, b settingsPairingAnswer) bool { return reflect.DeepEqual(a, b) }),
	}
	r.showDialog(k.Env, "set-pairing", func(c kit.Ctx, closeDialog func()) kit.DialogSpec {
		return r.settingsPairingDialog(c, st, closeDialog)
	})
	r.settingsRequestPairing(st, settingsInitialHost(web))
}

// settingsRequestPairing asks the computer for a pairing link for host, in the
// background. The answer is shown by the dialog; a failure is also a notice, which
// the window shows as a snack bar. A request that the app's going to the background
// cancels is no failure: the dialog goes on waiting, and asks again as the app comes
// back. It is called on the main thread.
func (r *Root) settingsRequestPairing(st *settingsPairing, host string) {
	st.gen++
	gen := st.gen
	st.cancelled = false
	st.host.Set(host)
	st.pending.Set(true)
	before := st.answer.Peek()
	st.answer.Set(settingsPairingAnswer{code: before.code, matrix: before.matrix, expires: before.expires})
	resumes := r.service.Resumes()
	r.Do(func(ctx context.Context) error {
		code, err := r.service.WebPairing(ctx, host)
		var matrix [][]bool
		if err == nil {
			matrix, err = settingsQRMatrix(code.URL)
		}
		// A call that failed once the app had gone to the background was cancelled by it, whatever its error says.
		cancelled := err != nil && (ctx.Err() != nil || app.KindOf(err) == app.KindCanceled)
		r.later(func() {
			if st.gen != gen || st.closed {
				return
			}
			if cancelled {
				// The app may have come back before this runs, and then nothing tells the dialog: it asks again at once.
				if r.service.Resumes() != resumes {
					r.settingsRequestPairing(st, host)
				} else {
					st.cancelled = true
				}
				return
			}
			st.answer.Set(settingsPairingAnswer{code: code, matrix: matrix, expires: r.clock().Add(pairingLifetime), err: err})
			st.pending.Set(false)
		})
		return err
	}, "")
}

// The states of the code of the pairing dialog.
const (
	pairingShown = iota
	pairingFailed
	pairingWaiting
	pairingExpired
)

// countdown is how long is left of a pairing link, as minutes and seconds.
func countdown(left time.Duration) string {
	left = max(left.Round(time.Second), 0)
	return fmt.Sprintf("%d:%02d", int(left/time.Minute), int(left/time.Second)%60)
}

// settingsPairingDialog is the dialog with the code: the code itself, how long it
// works, the addresses to choose from when the computer has more than one, and the
// link and the certificate, which stay folded away. A code that no longer works, and one
// that could not be made, have a button that makes another.
func (r *Root) settingsPairingDialog(c kit.Ctx, st *settingsPairing, closeDialog func()) kit.DialogSpec {
	cs := c.Colors()
	res := r.src.web.use(c, one{})
	web := func() remote.WebState {
		web, _ := res.Get().Value()
		return web
	}
	hosts := func() []kit.Segment { return settingsHostChoices(web()) }
	// The time, which moves each second for as long as the dialog shows.
	now := ui.NewSignal(r.clock())
	window := ui.Current()
	var stop func()
	var tick func()
	tick = func() {
		now.Set(r.clock())
		stop = window.After(time.Second, tick)
	}
	stop = window.After(time.Second, tick)
	ui.OnCleanup(func() { stop() })
	// The request that the app's going to the background cancelled is asked again as the app comes back.
	ui.Watch(r.resumed.Get, func(int, int) {
		if st.cancelled && !st.closed {
			r.settingsRequestPairing(st, st.host.Peek())
		}
	})
	state := func() int {
		answer := st.answer.Get()
		switch {
		case answer.err != nil:
			return pairingFailed
		case answer.matrix == nil || st.pending.Get():
			return pairingWaiting
		case !now.Get().Before(answer.expires):
			return pairingExpired
		}
		return pairingShown
	}
	// A link that no longer works is neither shown nor copied. While another address is asked for, the one before stays.
	link := func() string {
		answer := st.answer.Get()
		if answer.err != nil || !answer.expires.IsZero() && !now.Get().Before(answer.expires) {
			return ""
		}
		return answer.code.URL
	}
	again := func(label func() string, id string) {
		kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: id, Kind: kit.TonalButton, Icon: "refresh", Label: label(),
				OnClick: func() { r.settingsRequestPairing(st, st.host.Peek()) },
			}
		})
	}
	return kit.DialogSpec{
		Icon: "qrCode", TitleFunc: msg("webPair"), MaxWidth: settingsPairingWidth,
		OnClose: func() { st.closed = true },
		Content: func() {
			ui.Column().Style(s.Gap(12), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.DynamicOn(state, func(state int) {
					switch state {
					case pairingFailed:
						kit.Label(c, func() string { return sdkErrorTextBy(tr, st.answer.Get().err) }, kit.Type(kit.BodyMedium), cs.Error,
							kit.Centered(), kit.Breakable())
						again(msg("actionRetry"), "retryPairing")
					case pairingExpired:
						kit.Label(c, msg("phoneSetPairExpired"), kit.Type(kit.BodyMedium), cs.OnSurface, kit.Centered(), kit.Breakable())
						again(msg("webPairNew"), "newPairing")
					case pairingWaiting:
						kit.LoadingIndicator(c, func() kit.LoadingSpec { return kit.LoadingSpec{ID: "pairing", Size: 48, Label: tr("loading")} })
					default:
						settingsQRCode(func() [][]bool { return st.answer.Get().matrix }, settingsPairingSize)
						kit.Label(c, msg("phonePairScan"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Centered(), kit.Breakable())
						kit.Label(c, msg("phoneSetPairOnce"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Centered(), kit.Breakable())
						kit.Label(c, func() string {
							return tr("phoneSetPairExpiresIn", "time", countdown(st.answer.Get().expires.Sub(now.Get())))
						},
							kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Centered())
					}
				})
				ui.Show(func() bool { return len(hosts()) > 1 }, func() {
					kit.ButtonGroup(c, func() kit.ButtonGroupSpec {
						return kit.ButtonGroupSpec{
							ID: "pair-hosts", Selected: st.host.Get(), Segments: hosts(),
							OnSelect: func(address string) { r.settingsRequestPairing(st, address) },
							MaxWidth: kit.DialogContentWidth(c, settingsPairingWidth), Collapse: true,
						}
					})
				})
				ui.Show(func() bool { return link() != "" }, func() {
					settingsPairingDetails(c, link, func() string { return web().Fingerprint })
				})
			})
		},
		Actions: []func(){
			func() {
				kit.Button(c, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "copy-link", Kind: kit.TextButton, Label: tr("webCopyLink"), Disabled: link() == "",
						OnClick: func() {
							settingsCopy(st.answer.Peek().code.URL)
							c.Env.ShowSnackbar(kit.Snack{Text: once("phoneCopied")})
						},
					}
				})
			},
			func() {
				kit.Button(c, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: closeDialog}
				})
			},
		},
	}
}

// settingsPairingDetails is the link and the certificate of the pairing, folded away
// under a button: the code is what a phone needs. It follows link and fingerprint.
func settingsPairingDetails(c kit.Ctx, link, fingerprint func() string) {
	cs := c.Colors()
	open := ui.NewSignal(false)
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		kit.Discloses(kit.Button(c, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "details", Kind: kit.TextButton, Label: tr("phonePairDetails"), Icon: "expandMore",
				OnClick: func() { open.Set(!open.Peek()) },
			}
		}), open.Get, expandedWords)
		kit.Collapsible(c, "details-body", open, func() {
			ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
				kit.Label(c, link, kit.Type(kit.BodySmall), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
				kit.Label(c, msg("phoneWebFingerprint"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable())
				kit.Label(c, fingerprint, kit.Type(kit.BodySmall), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable())
			})
		})
	})
}

// settingsHostChoices are the addresses that a pairing link can name: the public
// address first, then the others, each once. Each is labelled without its scheme,
// as the web labels them.
func settingsHostChoices(web remote.WebState) []kit.Segment {
	seen := map[string]bool{}
	var choices []kit.Segment
	add := func(address string) {
		if address == "" || seen[address] {
			return
		}
		seen[address] = true
		label := strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://")
		choices = append(choices, kit.Segment{Value: address, Label: label})
	}
	add(web.PublicAddress)
	for _, address := range web.Addresses {
		add(address)
	}
	return choices
}

// settingsInitialHost is the address that a pairing link names first: the public
// address when there is one, else the first address of the computer, else none, which
// lets the computer choose.
func settingsInitialHost(web remote.WebState) string {
	switch {
	case web.PublicAddress != "":
		return web.PublicAddress
	case len(web.Addresses) > 0:
		return web.Addresses[0]
	}
	return ""
}

// settingsQRMatrix encodes text as a QR code with the medium error correction, and
// returns its modules row by row, a true one being dark. The matrix has the quiet zone
// around the code, which a scanner needs.
func settingsQRMatrix(text string) ([][]bool, error) {
	code, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	return code.Bitmap(), nil
}

// settingsQRCode draws a matrix of settingsQRMatrix, which matrix gives, as a square of
// size dp. Each run of dark modules is one rectangle. It is drawn again as the matrix
// changes.
func settingsQRCode(matrix func() [][]bool, size float32) {
	el := ui.Column().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	ui.Effect(func() {
		matrix()
		el.Repaint()
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, settingsQRLight, 12)
		modules := ui.Untrack(matrix)
		if len(modules) == 0 {
			return
		}
		module := min(r.W, r.H) / float32(len(modules))
		for y, row := range modules {
			for x := 0; x < len(row); x++ {
				if !row[x] {
					continue
				}
				end := x
				for end < len(row) && row[end] {
					end++
				}
				p.Fill(ui.Rect{X: r.X + float32(x)*module, Y: r.Y + float32(y)*module, W: float32(end-x) * module, H: module}, settingsQRDark, 0)
				x = end
			}
		}
	})
}
