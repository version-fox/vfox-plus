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

// What the phone does with a vfox that is too old to change anything (docs/en/dev/ui-spec.md#vfox-status): the views offer
// nothing that changes it, and the pages say why, with the ways to upgrade it. The tabs say so on the strip of the
// environment (see environmentStrip).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// readOnly returns whether the vfox of the chosen environment is too old to change anything, which a binding follows.
func (r *Root) readOnly(k kit.Ctx) func() bool {
	view := r.environments(k)
	return func() bool { return view().outdated() }
}

// readOnlyApplies reports whether a page of kind has something that changes the vfox of the chosen environment, so that it
// says why it offers nothing of it where vfox is too old.
func readOnlyApplies(kind app.PageKind) bool {
	switch kind {
	case app.PageSDK, app.PageDownload, app.PagePlugins, app.PageProject, app.PageSystem, app.PageNotices:
		return true
	}
	return false
}

// readOnlyBanner says above a page that vfox is only read where it is too old, and offers the ways to upgrade it.
func (r *Root) readOnlyBanner(k kit.Ctx) {
	cs := k.Colors()
	view := r.environments(k)
	version := func() string {
		if vfox := view().vfox; vfox != nil {
			return vfox.Version
		}
		return ""
	}
	kit.Collapsible(k, "readOnly", func() bool { return view().outdated() }, func() {
		ui.Column().Style(s.Padding(8, 16, 0, 16)).Children(func() {
			kit.Card(k, kit.CardSpec{
				ID: "readOnlyCard", Color: cs.SecondaryContainer, Radius: kit.CornerLarge, Content: cs.OnSecondaryContainer,
				Children: func() {
					ui.Column().Style(s.Padding(12, 16), s.Gap(8)).Children(func() {
						ui.Row().Style(s.Gap(12)).Children(func() {
							kit.Icon(k, "warning", 24, cs.Error, 0)
							ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
								kit.Label(k, func() string { return tr("environmentReadOnlyTitle", "version", version()) },
									kit.Emph(kit.TitleSmall), cs.OnSecondaryContainer, kit.Breakable())
								kit.Label(k, msg("environmentReadOnly"), kit.Type(kit.BodyMedium), cs.OnSecondaryContainer, kit.Breakable())
							})
						})
						ui.Row().Style(s.Wrap(true), s.Gap(8), s.GapY(4), s.Justify(s.End)).Children(func() {
							installable := r.vfoxInstallable(k, view)
							ui.Show(installable, func() { r.installVfoxButton(k, view) })
							r.upgradeGuideButton(k)
						})
					})
				},
			})
		})
	})
}

// upgradeGuideButton opens the guide of vfox on installing it, which says how a newer one is.
func (r *Root) upgradeGuideButton(k kit.Ctx) {
	c := ui.Current()
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "upgradeGuide", Kind: kit.TextButton, Icon: "openInNew", Label: tr("environmentUpgrade"),
			OnClick: func() { c.OpenURL(vfoxGuide) },
		}
	})
}
