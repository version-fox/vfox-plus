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
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// unreachableGrace is how long the strip says nothing of a connection that broke while
// the phone was paired. The phone tries again after app.DefaultRetryDelay, and a break
// of a moment, as of a change of network, would move the pages down and up again.
const unreachableGrace = 5 * time.Second

// sessionStrip is the strip above the tabs that tells the state of the connection
// while the tabs are shown: the check of a saved computer that is under way, and a
// computer that does not answer, with the button that tries again, once a connection
// that broke has not come back for unreachableGrace. The other states need no strip: a
// phone that must pair again, or whose certificate changed, shows the pairing page; a
// paired phone shows nothing.
func (r *Root) sessionStrip(k kit.Ctx) {
	cs := k.Colors()
	// What the strip shows: nothing, the check, or the computer that does not answer.
	shown := func() app.Session {
		switch session := r.status.Get().Session; {
		case session == app.Connecting:
			return session
		case session == app.Unreachable && !r.quiet.Get():
			return session
		}
		return app.Paired
	}
	ui.DynamicOn(shown, func(session app.Session) {
		switch session {
		case app.Connecting:
			ui.Row().Style(k.Background(cs.SurfaceContainerHigh), s.Padding(12, 16, 12, 16), s.Gap(12)).Children(func() {
				kit.LoadingIndicator(k, func() kit.LoadingSpec {
					return kit.LoadingSpec{ID: "connecting", Size: 24, Label: tr("phoneSessionConnecting")}
				})
				kit.Label(k, msg("phoneSessionConnecting"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).Style(s.Grow(1), s.Shrink(1))
			})
		case app.Unreachable:
			ui.Row().Style(k.Background(cs.ErrorContainer), s.Padding(8, 16, 8, 16), s.Gap(8)).Children(func() {
				kit.Icon(k, "warning", 24, cs.OnErrorContainer, 0)
				kit.Label(k, func() string { return noticeText(app.KindUnreachable) }, kit.Type(kit.BodyMedium), cs.OnErrorContainer).Style(s.Grow(1), s.Shrink(1))
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:      "retry",
						Kind:    kit.TextButton,
						Label:   tr("actionRetry"),
						Icon:    "retry",
						OnClick: r.service.Refresh,
					}
				})
			})
		}
	})
}
