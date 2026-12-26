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

// What needs the person, on the overview: the notices that are new, which the computer decides (notices.go), and the health of vfox,
// which is asked for. What a finding offers, and says of itself, is here; the rows are in notices_rows.go.

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// healthNow is how the health of vfox stands on the overview, which is not a notice: it is being read, or it could not be.
type healthNow struct {
	// checking says that vfox, or its health, is being read.
	checking bool
	// failed says that its health could not be read, or that vfox does not run.
	failed bool
}

// healthOf says how the health of vfox of the chosen environment stands, which a binding that calls it follows. The health is asked for once
// the computer has said how vfox is, or could not say, and of a vfox that runs and is new enough alone: an outdated vfox has no health check, and
// one that does not run is not asked for it on the phone's own (see environmentView.ready): the person has the computer check it again.
func healthOf(data overviewData) healthNow {
	view := data.view()
	known := data.known()
	now := healthNow{checking: !known}
	switch {
	case view.ready():
		report := data.doctor()
		_, loaded := report.Value()
		switch {
		case report.Err() != nil:
			now.failed = true
		case !loaded:
			now.checking = true
		}
	case view.vfox != nil && (view.vfox.Availability == remote.AvailabilityChecking || view.vfox.Availability == remote.AvailabilityUnknown):
		now.checking = true
	case known && !view.outdated():
		now.failed = true
	}
	return now
}

// overviewAttention lists what needs the person: the notices that are new, which the computer decides (pages.OverviewOf lists the first of
// them), each with the button that marks it as read, and the way to all of them. When there is none, it says why, with the button that
// checks the health again, and a computer that is older than the phone says that it has none to give. The header has the button that marks
// every notice as read, while two are new, and the one that opens the page of all the notices.
//
// What is not a notice stays as it was: while the health of vfox is read for the first time the section says that it loads, and where it
// could not be read, or vfox does not run, a row says why, with the button that checks again. The phone still has the computer read the
// projects, the SDKs of the system and the health (the overview reads them), which is what the notices are made of, and works out nothing of
// them itself.
func (r *Root) overviewAttention(k kit.Ctx, data overviewData, in *kit.Arrivals) {
	cs := k.Colors()
	snapshot := snapshotOf(data.notices)
	by := noticesByID(snapshot)
	list := ui.NewMemoFunc(func() pages.OverviewList {
		return pages.OverviewOf(snapshot(), r.allNotices.Get())
	}, func(a, b pages.OverviewList) bool { return reflect.DeepEqual(a, b) })
	state := ui.NewMemo(func() int { return noticesStateOf(data.notices()) })
	health := ui.NewMemo(func() healthNow { return healthOf(data) })
	failure := func() (func(), error) { return r.healthFailure(data) }
	projects := func() remote.Projects {
		list, _ := data.projects().Value()
		return list
	}
	// The notices that are listed, which the keyboard focus goes through as one is marked.
	listed := func() []string {
		shown := list.Get().Shown
		ids := make([]string, len(shown))
		for i, n := range shown {
			ids[i] = n.ID
		}
		return ids
	}
	// What is ignored is listed under the notices that are new, folded, as on their page.
	ignored := ui.NewMemoFunc(func() []remote.DoctorFinding {
		report, _ := data.doctor().Value()
		return ignoredOf(report)
	}, func(a, b []remote.DoctorFinding) bool { return reflect.DeepEqual(a, b) })
	ignoredOpen := ui.NewSignal(false)
	// The rows are made once for the section and the list of them follows them: they are items with parts that are made
	// as the notice is, so they are not told apart by what they hold.
	rows := ui.NewMemoFunc(func() []kit.ListItemSpec {
		l, st, h := list.Get(), state.Get(), health.Get()
		var items []kit.ListItemSpec
		switch st {
		case noticesOld:
			items = append(items, r.noticesOldRow(k))
		case noticesFailed:
			items = append(items, r.noticesFailedRow(k, data))
		}
		readOnly := data.view().outdated()
		for _, n := range l.Shown {
			items = append(items, r.overviewRow(k, n, by, listed, projects, readOnly))
		}
		if h.failed {
			items = append(items, r.healthFailed(k, failure))
		}
		if (st == noticesListed || st == noticesNone) && len(l.Shown) == 0 && !h.failed && !h.checking {
			items = append(items, r.nothingRow(k, l, data.view().ready()))
		}
		return items
	}, nil)
	// A vfox that is too old has no health check, so nothing is known to need attention, and the section does not say that nothing does,
	// as on the desktop and in the web interface: it is there while something needs attention, new or read, or says that the computer has
	// no notices to give.
	silent := func() bool {
		l := list.Get()
		return data.view().outdated() && len(l.Shown) == 0 && l.Read == 0 && state.Get() != noticesOld
	}
	ui.Show(func() bool { return !silent() }, func() {
		ui.Column().Key("attention").Style(s.Gap(8)).Children(func() {
			in.Rise(k, kit.GroupHeader(k, msg("overviewAttention"), func() { r.attentionActions(k, list.Get, state.Get) }).Style(s.Align(s.Center)))
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				// The notices come in one after another, a notice that is marked collapses out and those after it follow, on a spring
				// that draws no layer (kit.CollapseRoom).
				arrivingList(k, in, rows.Get)
			})
			ui.Show(func() bool {
				l := list.Get()
				return l.Hidden > 0 || r.allNotices.Get() && l.Unread > pages.OverviewShown
			}, func() {
				r.noticesToggle(k, in, func() int { return list.Get().Unread })
			})
			ui.Show(func() bool { return state.Get() == noticesLoading || health.Get().checking }, func() {
				kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).Style(s.Margin(0, 16))
			})
			r.ignoredSection(k, ignored.Get, ignoredOpen)
		})
	})
}

// attentionActions are the buttons at the end of the header of the section: the one that marks every notice that is new as read, which is there
// while two are, and the one that opens the page of all the notices, which is there once the computer has said them.
func (r *Root) attentionActions(k kit.Ctx, list func() pages.OverviewList, state func() int) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		r.markAllButton(k, func() bool { return list().Unread >= 2 }, func() *focusHandle { return r.noticesAll })
		ui.Show(func() bool { st := state(); return st == noticesListed || st == noticesNone }, func() {
			handle := &focusHandle{}
			handle.el = kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "allNotices", Kind: kit.TextButton, Label: tr("noticesAll"), OnClick: r.openNotices}
			})
			r.noticesAll = handle
			ui.OnCleanup(func() {
				if r.noticesAll == handle {
					r.noticesAll = nil
				}
			})
		})
	})
}

// noticesToggle is the button under the notices of the overview that lists all of those that are new, or the first ones only. unread is how
// many are new. It comes in on its turn, as the part of its page that it is (kit.Arrivals).
func (r *Root) noticesToggle(k kit.Ctx, in *kit.Arrivals, unread func() int) {
	in.Rise(k, ui.Row().Children(func() {
		kit.Button(k, func() kit.ButtonSpec {
			label, icon := tr("noticesShowAll", "count", unread()), "expandMore"
			if r.allNotices.Get() {
				label, icon = tr("findingsShowFewer"), "expandLess"
			}
			return kit.ButtonSpec{
				// The number rolls as a notice comes or is read; the label that says fewer says no number, and is a plain label.
				ID: "notices-all", Kind: kit.TextButton, Icon: icon, Label: label, Count: unread,
				OnClick: func() { r.allNotices.Set(!r.allNotices.Peek()) },
			}
		}).Expanded(r.allNotices)
	}))
}

// nothingRow is the row that says why the overview lists no notice: that nothing needs attention, or that what does was marked as read. Where
// vfox runs it has the button that checks the health again. Its mark is the small picture of what has nothing to do, which breathes while a
// finger touches it (calmMark).
func (r *Root) nothingRow(k kit.Ctx, list pages.OverviewList, checks bool) kit.ListItemSpec {
	cs := k.Colors()
	item := kit.ListItemSpec{
		ID: "healthy",
		Leading: func(func() kit.Color) {
			calmMark(k, "attention-calm", calmMarkSize, calmMarkIcon, shapes.ShapeSunny, "succeeded", cs.PrimaryContainer, cs.OnPrimaryContainer)
		},
		Title: list.Empty(tr),
	}
	if list.Read > 0 {
		// How many that were read still need attention changes while the row is watched, and rolls.
		item.TitleCount = func() int { return list.Read }
	}
	if checks {
		item.Trailing = func() { r.checkHealthButton(k, r.service.RefreshDoctor) }
	}
	return item
}

// noticesOldRow is the row that says that the computer is older than the phone, and has no notices to show.
func (r *Root) noticesOldRow(k kit.Ctx) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:      "noticesOld",
		Leading: func(foreground func() kit.Color) { kit.Icon(k, "notices", 24, foreground, 0) },
		Title:   tr("phoneNoticesOld"),
	}
}

// noticesFailedRow is the row that says that the computer did not give the notices, and why, with the button that asks again.
func (r *Root) noticesFailedRow(k kit.Ctx, data overviewData) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:      "noticesFailed",
		Leading: func(foreground func() kit.Color) { kit.Icon(k, "notices", 24, foreground, 0) },
		Title:   tr("noticesLoadError"),
		SubtitleWidget: func(func() kit.Color) {
			kit.Label(k, func() string { return noticeText(app.KindOf(data.notices().Err())) }, kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable())
		},
		Trailing: func() { r.retryNoticesButton(k) },
	}
}

// healthFailure is what checks the health of vfox again, and why it cannot be
// checked: the health check that failed, or a vfox that does not run, or that the
// computer could not say how it is, which it is asked to check again.
func (r *Root) healthFailure(data overviewData) (check func(), err error) {
	if data.view().ready() {
		return r.service.RefreshDoctor, data.doctor().Err()
	}
	err = data.inventory().Err()
	if data.view().vfox != nil || err == nil {
		err = remote.ErrUnavailable
	}
	return r.checkVfox, err
}

// healthFailed is the item of a health check that failed, or that cannot be made
// since vfox does not run, with the button that checks again. failure gives why, and
// what checks again, which the item follows.
func (r *Root) healthFailed(k kit.Ctx, failure func() (func(), error)) kit.ListItemSpec {
	return kit.ListItemSpec{
		ID:    "healthFailed",
		Title: tr("phoneDoctorTitle"),
		SubtitleWidget: func(func() kit.Color) {
			kit.Label(k, func() string {
				_, err := failure()
				return noticeText(app.KindOf(err))
			}, kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable())
		},
		Trailing: func() {
			r.checkHealthButton(k, func() {
				check, _ := failure()
				check()
			})
		},
	}
}

// checkHealthButton checks the health of vfox and of the SDKs again, as check
// does.
func (r *Root) checkHealthButton(k kit.Ctx, check func()) {
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "check", Kind: kit.TonalButton, Label: tr("doctorCheck"), OnClick: check,
		}
	})
}

// checkVfox has the computer check again a vfox that does not run, once.
func (r *Root) checkVfox() {
	r.Do(r.service.CheckVfox, "")
}

// findingRun is what does what can be done about a finding, which asks first where it removes something; nil for a finding that
// nothing can be done about. What can be done is what the computer says (the notice has it), which it works out from what vfox
// suggests. It says no text: the label of the button that runs it is findingLabel, which a binding follows.
func (r *Root) findingRun(env *kit.Env, finding remote.DoctorFinding) func() {
	request, ok := finding.Request()
	if !ok {
		return nil
	}
	run := func() {
		// Where it asked first, a task may have started meanwhile.
		if !ui.Untrack(func() bool { return r.installingFinding(finding) }) {
			r.queueTask(request)
		}
	}
	subject := findingSubject(finding)
	ask := func(icon string, title, body, label func() string) func() {
		return func() { r.confirmDialog(env, "fix/"+subject, icon, title, body, label, true, run) }
	}
	switch finding.Action {
	case remote.ActionReinstall:
		return ask("refresh", msg("findingReinstallTitle", "name", subject), msg("findingReinstallBody"), msg("versionReinstall"))
	case remote.ActionUnlink:
		return ask("link", msg("findingUnlinkTitle", "name", subject), msg("findingUnlinkBody"), msg("findingUnlink"))
	case remote.ActionUnsetAlias:
		return ask("alias", msg("findingUnsetAliasTitle", "name", finding.Alias), msg("findingUnsetAliasBody"), msg("findingUnsetAlias"))
	}
	return run
}

// installingFinding reports whether a task of the environment shown installs the version that the fix of the finding would
// install, or install again, so that it is not queued a second time. A binding follows the tasks.
func (r *Root) installingFinding(finding remote.DoctorFinding) bool {
	if finding.Action != remote.ActionInstall && finding.Action != remote.ActionReinstall {
		return false
	}
	_, busy := installingTask(r.tasks.Get().Tasks, r.place.Get().Environment, finding.Sdk, finding.Version)
	return busy
}

// findingLabel is the label of the button of what can be done about a finding, which a binding follows.
func findingLabel(finding remote.DoctorFinding) string {
	switch finding.Action {
	case remote.ActionReinstall:
		return tr("versionReinstall")
	case remote.ActionUnlink:
		return tr("findingUnlink")
	case remote.ActionUnsetAlias:
		return tr("findingUnsetAlias")
	case remote.ActionAdopt:
		return tr("doctorAdopt")
	case remote.ActionInstall:
		return tr("overviewInstall")
	}
	return tr("systemAddPlugin")
}

// showFinding shows what vfox says of a finding: its message, what changed since
// vfox installed or linked the version, and what vfox suggests.
func (r *Root) showFinding(env *kit.Env, finding remote.DoctorFinding) {
	r.showDialog(env, "finding", func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		actions := []func(){func() {
			kit.Button(c, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: tr("actionClose"), OnClick: close}
			})
		}}
		// A finding is ignored from its details, where the computer can, and one that is ignored is shown again where a rule of
		// vfox+ hides it.
		view, ignores := r.environments(c), r.supports(c, remote.FeatureIgnoreFindings)
		switch {
		case !finding.Ignored && canIgnore(finding):
			actions = append(actions, func() {
				ui.Show(ignores, func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "ignore", Kind: kit.TextButton, Icon: "ignoreFinding", Label: tr("findingIgnore"),
							OnClick: func() {
								close()
								r.ignoreFinding(finding)
							},
						}
					})
				})
			})
		case finding.Ignored && finding.Rule != "":
			actions = append(actions, func() {
				kit.Button(c, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "restore", Kind: kit.TextButton, Icon: "restoreFinding", Label: tr("findingStopIgnoring"),
						OnClick: func() {
							close()
							r.stopIgnoring(finding)
						},
					}
				})
			})
		}
		// What can be done about it changes vfox, which one that is only read is not asked.
		if run := r.findingRun(env, finding); run != nil {
			actions = append(actions, func() {
				ui.Show(func() bool { return !view().outdated() }, func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "fix", Kind: kit.FilledButton, Label: findingLabel(finding), Disabled: r.installingFinding(finding),
							OnClick: func() {
								close()
								run()
							}}
					})
				})
			})
		}
		text := finding.Message
		if text == "" {
			text = finding.ID
		}
		title := findingSubject(finding)
		if title == "" {
			title = finding.ID
		}
		return kit.DialogSpec{
			Icon: "health", Title: title,
			Content: func() {
				// The text of the dialog starts where the titles of its groups do.
				kit.Label(c, text, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable()).Style(s.Margin(0, 16))
				if keys := slices.Sorted(maps.Keys(finding.Detail)); finding.ID == vfox.FindingDrift && len(keys) > 0 {
					kit.GroupHeader(c, msg("findingChanges"), nil)
					for _, fact := range keys {
						was, now, ok := strings.Cut(finding.Detail[fact], " -> ")
						if !ok {
							continue
						}
						kit.Label(c, msg("findingChange", "fact", fact, "was", was, "now", now),
							kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable()).Key("change/" + fact).Style(s.Margin(4, 16, 0, 16))
					}
				}
				if len(finding.Hints) > 0 || len(finding.Fix) > 0 {
					kit.GroupHeader(c, msg("findingHints"), nil)
					for i, hint := range finding.Hints {
						kit.Label(c, hint, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Key("hint" + strconv.Itoa(i)).Style(s.Margin(4, 16, 0, 16))
					}
					for i, fix := range finding.Fix {
						kit.Label(c, fix, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Monospace(), kit.Breakable(), kit.Selectable()).
							Key("fix" + strconv.Itoa(i)).Style(s.Margin(8, 16, 0, 16))
					}
				}
			},
			Actions: actions,
		}
	})
}

// findingSubject names what a finding is about: the SDK, with its version after an @ (pages.FindingSubject).
func findingSubject(finding remote.DoctorFinding) string {
	return pages.FindingSubject(vfox.DoctorFinding{ID: finding.ID, Sdk: finding.Sdk, Version: finding.Version})
}
