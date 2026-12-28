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

// Ignoring a finding of the health check: the computer keeps what is ignored and leaves it out of the notices. It is done at
// once and offered back, as it changes nothing of the SDKs; the page of the notices lists what is ignored, folded, with the way
// to take it back.

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// vfoxFinding is finding as the packages that the desktop shares read it.
func vfoxFinding(finding remote.DoctorFinding) vfox.DoctorFinding {
	return vfox.DoctorFinding{ID: finding.ID, Severity: finding.Severity, Sdk: finding.Sdk, Version: finding.Version, Message: finding.Message}
}

// canIgnore reports whether vfox can name the finding, as ignoring it asks for.
func canIgnore(finding remote.DoctorFinding) bool { return vfox.RuleOf(vfoxFinding(finding)).Valid() }

// sameFinding reports whether finding and other are findings of one check about one version.
func sameFinding(finding remote.DoctorFinding, other *notice.Finding) bool {
	return other != nil && finding.ID == other.ID && finding.Sdk == other.Sdk && finding.Version == other.Version
}

// ignoredOf are the findings of the report that are ignored.
func ignoredOf(report remote.DoctorReport) []remote.DoctorFinding {
	var ignored []remote.DoctorFinding
	for _, finding := range report.Findings {
		if finding.Ignored {
			ignored = append(ignored, finding)
		}
	}
	return ignored
}

// withoutIgnored is snapshot without the notices that were resolved because their findings are ignored: nothing was put right,
// and what is ignored is listed on its own.
func withoutIgnored(snapshot notice.Snapshot, ignored []remote.DoctorFinding) notice.Snapshot {
	if len(ignored) == 0 {
		return snapshot
	}
	snapshot.Notices = slices.DeleteFunc(slices.Clone(snapshot.Notices), func(n notice.Notice) bool {
		return n.State == notice.StateResolved && n.Kind == notice.KindFinding &&
			slices.ContainsFunc(ignored, func(finding remote.DoctorFinding) bool { return sameFinding(finding, n.Finding) })
	})
	return snapshot
}

// ignoreFinding has the computer ignore the finding, and says so with the Undo that takes it back.
func (r *Root) ignoreFinding(finding remote.DoctorFinding) {
	place := r.service.Place()
	title := pages.FindingTitle(once, vfoxFinding(finding))
	r.Do(func(ctx context.Context) error {
		rule, err := r.service.IgnoreFindingAt(ctx, place, finding)
		switch {
		case app.Unsaved(err):
			// The computer hides it until vfox+ ends there, so the Undo is offered; its answer holds no rule, which is the one that the computer
			// makes of a finding.
			rule = vfox.RuleOf(vfoxFinding(finding)).String()
		case err != nil:
			return r.sayRefusal(err)
		}
		r.later(func() {
			r.offer(place, kit.Snack{
				Text: once("findingIgnored", "title", title), Action: once("actionUndo"), Group: undoGroup(place, "ignore", rule),
				OnAction: func() { r.restoreFinding(place, rule) },
			})
		})
		return err
	}, "")
}

// stopIgnoring has the computer show again the finding that a rule of vfox+ hides, and says so, in place of the offer to undo
// the ignoring, which has nothing left to take back.
func (r *Root) stopIgnoring(finding remote.DoctorFinding) {
	place := r.service.Place()
	title := pages.FindingTitle(once, vfoxFinding(finding))
	r.Do(func(ctx context.Context) error {
		err := r.service.RestoreFindingAt(ctx, place, finding.Rule)
		if err != nil && !app.Unsaved(err) {
			return r.sayRefusal(err)
		}
		r.later(func() {
			r.env.ShowSnackbar(kit.Snack{
				Text: once("findingRestored", "title", title), Group: undoGroup(place, "ignore", finding.Rule), Where: r.onceLeft(place),
			})
		})
		return err
	}, "")
}

// restoreFinding is the Undo of ignoring: it has the computer show again what rule ignored, in the place where it was ignored.
// It is called on the main thread.
func (r *Root) restoreFinding(place app.Place, rule string) {
	subject := r.subjectAt(place, "")
	r.service.DoUndo(func(ctx context.Context) error {
		return r.sayRefusalOf(subject, r.service.RestoreFindingAt(ctx, place, rule))
	})
}

// ignoreButton is the icon button at the end of the row of a finding that ignores it; before runs first, as to give the
// keyboard focus to the next row. There is none for a finding that vfox cannot name, nor with a computer with an older
// vfox+, which cannot ignore it.
func (r *Root) ignoreButton(k kit.Ctx, finding func() remote.DoctorFinding, before func()) {
	supported := r.supports(k, remote.FeatureIgnoreFindings)
	ui.Show(func() bool { return supported() && canIgnore(finding()) }, func() {
		kit.IconButton(k, func() kit.IconButtonSpec {
			f := finding()
			return kit.IconButtonSpec{
				ID: "ignore", Icon: "ignoreFinding", Tooltip: tr("findingIgnore"),
				Name: tr("findingIgnoreNamed", "name", pages.FindingTitle(tr, vfoxFinding(f))),
				OnClick: func() {
					f := ui.Untrack(finding)
					if before != nil {
						before()
					}
					r.ignoreFinding(f)
				},
			}
		})
	})
}

// ignoredSection says how many findings are ignored, and lists them, folded, each with the button that takes the ignoring
// back; nothing where none is. ignored gives them, which it follows, and open says whether the list is unfolded.
func (r *Root) ignoredSection(k kit.Ctx, ignored func() []remote.DoctorFinding, open *ui.Signal[bool]) {
	cs := k.Colors()
	count := func() int { return len(ignored()) }
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.Column().Key("ignored").Style(s.Gap(2), s.Padding(8, 0, 0, 0)).Children(func() {
			ui.Row().Children(func() {
				kit.Discloses(kit.Button(k, func() kit.ButtonSpec {
					icon := "expandMore"
					if open.Get() {
						icon = "expandLess"
					}
					return kit.ButtonSpec{
						// The number rolls as a finding is ignored, or taken back.
						ID: "ignoredFindings", Kind: kit.TextButton, Icon: icon, Label: tr("findingsIgnored", "count", count()), Count: count,
						OnClick: func() { open.Set(!open.Peek()) },
					}
				}), open.Get, expandedWords)
			})
			ui.Show(open.Get, func() {
				kit.Label(k, msg("findingIgnoreHelp"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant, kit.Breakable()).
					Style(s.Margin(0, 16, 8, 16))
				kit.ListGroup(k, func() []kit.ListItemSpec {
					var rows []kit.ListItemSpec
					for _, finding := range ignored() {
						rows = append(rows, r.ignoredItem(k, finding))
					}
					return rows
				})
			})
		})
	})
}

// ignoredItem is the row of a finding that is ignored, with the button that takes the ignoring back where a rule of vfox+
// does it: what vfox itself ignores is not the application's to take back.
func (r *Root) ignoredItem(k kit.Ctx, finding remote.DoctorFinding) kit.ListItemSpec {
	title := pages.FindingTitle(tr, vfoxFinding(finding))
	item := kit.ListItemSpec{
		ID:   "ignored:" + finding.ID + ":" + finding.Sdk + "@" + finding.Version,
		Name: title, Title: title, Subtitle: findingSubject(finding),
		Leading: func(foreground func() kit.Color) { kit.Icon(k, "ignoreFinding", 24, foreground, 0) },
		OnClick: func() { r.showFinding(k.Env, finding) },
	}
	if finding.Rule == "" {
		item.Subtitle = sdkJoin(" · ", findingSubject(finding), tr("configListReadOnly"))
		return item
	}
	item.Below = func() {
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: "restoreFinding", Kind: kit.TextButton, Icon: "restoreFinding", Label: tr("findingStopIgnoring"),
					Name:    tr("findingStopIgnoring") + ": " + pages.FindingTitle(tr, vfoxFinding(finding)),
					OnClick: func() { r.stopIgnoring(finding) },
				}
			})
		})
	}
	return item
}
