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

// What needs the person, on the overview: the projects that miss versions, and what
// the health check of vfox finds.

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// findingsShown is how many findings of the health check the overview lists before
// it is asked for all of them.
const findingsShown = 5

// attentionNow is what needs the person, as overviewAttention lists it: the items,
// how many findings the health check has, and whether something is still being read.
type attentionNow struct {
	items    []kit.ListItemSpec
	findings int
	checking bool
}

// overviewAttention lists what needs the person: each project that misses versions,
// the SDKs of the system that vfox does not manage yet, and the worst findings of
// the health check, with the action of those that have one, and the way to all of
// them.
// When there is nothing, it says so, with the button that checks the health again. An
// outdated vfox has no health check, so its group is there only for the projects.
// A vfox that does not run is not asked for it on the phone's own (see
// environmentView.ready): the person has the computer check it again. It follows what
// it lists.
func (r *Root) overviewAttention(k kit.Ctx, data overviewData) {
	cs := k.Colors()
	failure := func() (func(), error) { return r.healthFailure(data) }
	now := func() attentionNow { return r.attention(k, data, failure) }
	summary := ui.NewMemo(func() [3]int {
		n := now()
		return [3]int{len(n.items), n.findings, int(kit.Flag(n.checking))}
	})
	ui.Show(func() bool { n := summary.Get(); return n[0] > 0 || n[2] > 0 }, func() {
		ui.Column().Key("attention").Style(s.Gap(8)).Children(func() {
			kit.GroupHeader(k, msg("overviewAttention"), nil)
			ui.Show(func() bool { return summary.Get()[0] > 0 }, func() {
				kit.ListGroup(k, func() []kit.ListItemSpec { return now().items })
			})
			ui.Show(func() bool { return summary.Get()[1] > findingsShown }, func() {
				r.findingsToggle(k, func() int { return summary.Get()[1] })
			})
			ui.Show(func() bool { return summary.Get()[2] > 0 }, func() {
				kit.Label(k, msg("loading"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant).Style(s.Margin(0, 16))
			})
		})
	})
}

// attention is what needs the person (see overviewAttention), which a binding that
// calls it follows. failure is why the health cannot be checked.
func (r *Root) attention(k kit.Ctx, data overviewData, failure func() (func(), error)) attentionNow {
	cs := k.Colors()
	view := data.view()
	projects, _ := data.projects().Value()
	var now attentionNow
	for _, project := range projects.Projects {
		if project.Missing > 0 {
			now.items = append(now.items, r.attentionProject(k, project))
		}
	}
	// The health is asked for once the computer has said how vfox is, or could not
	// say.
	known := data.known()
	now.checking = !known
	if known && !view.outdated() {
		if item, ok := r.systemItem(k, data); ok {
			now.items = append(now.items, item)
		}
	}
	switch {
	case view.ready():
		report := data.doctor()
		value, loaded := report.Value()
		attention := value.Attention()
		switch {
		case report.Err() != nil:
			now.items = append(now.items, r.healthFailed(k, failure))
		case !loaded:
			now.checking = true
		case len(attention) > 0:
			now.findings = len(attention)
			if now.findings > findingsShown && !r.allFindings.Get() {
				attention = attention[:findingsShown]
			}
			for i := range attention {
				now.items = append(now.items, r.findingItem(k, i, data))
			}
		case len(now.items) == 0:
			now.items = append(now.items, kit.ListItemSpec{
				ID:       "healthy",
				Leading:  func(func() kit.Color) { kit.Icon(k, "succeeded", 24, cs.Primary, 1) },
				Title:    tr("doctorNoProblems"),
				Trailing: func() { r.checkHealthButton(k, r.service.RefreshDoctor) },
			})
		}
	case view.vfox != nil && (view.vfox.Availability == remote.AvailabilityChecking || view.vfox.Availability == remote.AvailabilityUnknown):
		now.checking = true
	case known && !view.outdated():
		now.items = append(now.items, r.healthFailed(k, failure))
	}
	return now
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

// findingsToggle is the button under the findings of the overview that lists all
// of them, or the first ones only. findings is how many there are.
func (r *Root) findingsToggle(k kit.Ctx, findings func() int) {
	ui.Row().Children(func() {
		kit.Button(k, func() kit.ButtonSpec {
			label, icon := tr("findingsShowAll", "count", findings()), "expandMore"
			if r.allFindings.Get() {
				label, icon = tr("findingsShowFewer"), "expandLess"
			}
			return kit.ButtonSpec{
				ID: "findings-all", Kind: kit.TextButton, Icon: icon, Label: label,
				OnClick: func() { r.allFindings.Set(!r.allFindings.Peek()) },
			}
		})
	})
}

// attentionTitle says how many versions a project misses.
func attentionTitle(project remote.Project) string {
	return tr("overviewMissing", "name", project.Name, "count", project.Missing)
}

// missingTools names the versions that a project asks for and misses, such as
// "nodejs 22, golang 1.27.0".
func missingTools(project remote.Project) string {
	var texts []string
	for _, tool := range project.Tools {
		if tool.Missing() {
			texts = append(texts, unbroken(tool.Sdk, tool.Required))
		}
	}
	return summary(texts, ", ")
}

// attentionProject is the item of a project that misses versions: which, and the
// button that installs those that only installing puts right. It opens the project. A
// binding makes it, and follows the tasks that install what the project misses.
func (r *Root) attentionProject(k kit.Ctx, project remote.Project) kit.ListItemSpec {
	path := project.Path
	item := kit.ListItemSpec{
		ID:       "project/" + path,
		Name:     attentionTitle(project),
		Leading:  func(func() kit.Color) { kit.Icon(k, "projects", 24, k.Colors().Error, 0) },
		Title:    attentionTitle(project),
		Subtitle: missingTools(project),
		OnClick:  r.openProject(path),
	}
	if count, _ := r.installable(project); count > 0 {
		item.Trailing = func() {
			kit.Button(k, func() kit.ButtonSpec {
				count, waiting := r.installable(project)
				return kit.ButtonSpec{
					ID:       "fill",
					Kind:     kit.TonalButton,
					Label:    tr("overviewInstall"),
					Disabled: waiting == count,
					OnClick:  func() { r.installProject(project, "phoneStatusQueued") },
				}
			})
		}
	}
	return item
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

// systemItem says how many SDKs of the system vfox does not manage yet and can
// link, where it has found any, and opens their page.
func (r *Root) systemItem(k kit.Ctx, data overviewData) (kit.ListItemSpec, bool) {
	system, loaded := data.system().Value()
	if !loaded {
		return kit.ListItemSpec{}, false
	}
	n := unmanaged(system)
	if n == 0 {
		return kit.ListItemSpec{}, false
	}
	title := tr("systemOverview", "count", n)
	return kit.ListItemSpec{
		ID: "system", Title: title, Wrap: true,
		Leading: func(foreground func() kit.Color) { kit.Icon(k, "detect", 24, foreground, 0) },
		Trailing: func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "systemView", Kind: kit.TonalButton, Label: tr("systemView"), OnClick: r.openSystem}
			})
		},
		OnClick: r.openSystem,
	}, true
}

// findingAt returns the finding at index of the health check, which a binding
// follows: what the item of the index shows changes with it.
func findingAt(data overviewData, index int) func() remote.DoctorFinding {
	return func() remote.DoctorFinding {
		report, _ := data.doctor().Value()
		if attention := report.Attention(); index < len(attention) {
			return attention[index]
		}
		return remote.DoctorFinding{}
	}
}

// findingItem is the finding at index of the health check: what it is, in a few
// words, its severity, and the action that fixes it, when it has one. A press shows
// its details. A binding makes it; what its parts show follows the finding there.
func (r *Root) findingItem(k kit.Ctx, index int, data overviewData) kit.ListItemSpec {
	env := k.Env
	finding := findingAt(data, index)
	shown := finding()
	item := kit.ListItemSpec{
		ID:       index,
		Title:    findingTitle(shown),
		Subtitle: findingSeverity(shown.Severity),
		Wrap:     true,
		Leading: func(foreground func() kit.Color) {
			ui.DynamicOn(func() string { return finding().Sdk }, func(sdk string) {
				if sdk == "" {
					kit.Icon(k, "health", 24, foreground, 0)
					return
				}
				sdkAvatar(k, sdk, 40)
			})
		},
		OnClick: func() { r.showFinding(env, finding()) },
	}
	if _, run := r.findingAction(env, shown); run != nil {
		item.Trailing = func() {
			kit.Button(k, func() kit.ButtonSpec {
				label, _ := r.findingAction(env, finding())
				return kit.ButtonSpec{ID: "fix", Kind: kit.TonalButton, Label: label, OnClick: func() {
					if _, run := r.findingAction(env, finding()); run != nil {
						run()
					}
				}}
			})
		}
	}
	return item
}

// findingAction is the label of what can be done about a finding and what does it,
// which asks first where it removes something; none for a finding that nothing
// can be done about.
func (r *Root) findingAction(env *kit.Env, finding remote.DoctorFinding) (string, func()) {
	finding = finding.WithAction()
	request, ok := finding.Request()
	if !ok {
		return "", nil
	}
	run := func() { r.queueTask(request) }
	subject := findingSubject(finding)
	ask := func(icon string, title, body, label func() string) (string, func()) {
		return label(), func() { r.confirmDialog(env, "fix/"+subject, icon, title, body, label, true, run) }
	}
	switch finding.Action {
	case remote.ActionReinstall:
		return ask("refresh", msg("findingReinstallTitle", "name", subject), msg("findingReinstallBody"), msg("versionReinstall"))
	case remote.ActionUnlink:
		return ask("link", msg("findingUnlinkTitle", "name", subject), msg("findingUnlinkBody"), msg("findingUnlink"))
	case remote.ActionUnsetAlias:
		return ask("alias", msg("findingUnsetAliasTitle", "name", finding.Alias), msg("findingUnsetAliasBody"),
			msg("findingUnsetAlias"))
	case remote.ActionAdopt:
		return tr("doctorAdopt"), run
	case remote.ActionInstall:
		return tr("overviewInstall"), run
	}
	return tr("systemAddPlugin"), run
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
		if label, run := r.findingAction(env, finding); run != nil {
			actions = append(actions, func() {
				kit.Button(c, kit.ButtonSpec{ID: "fix", Kind: kit.FilledButton, Label: label, OnClick: func() {
					close()
					run()
				}})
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

// findingTitle says in a few words what a finding is, in the language of the
// phone; the message of vfox is in its details.
func findingTitle(finding remote.DoctorFinding) string {
	key := map[string]string{
		vfox.FindingDrift: "findingTitleDrift", vfox.FindingNoReceipt: "findingTitleNoReceipt",
		vfox.FindingFingerprintFailed: "findingTitleFingerprint", vfox.FindingLinkDangling: "findingTitleDangling",
		vfox.FindingPayloadEmpty: "findingTitleEmpty", vfox.FindingEnvKeysFailed: "findingTitleEnvKeys",
		vfox.FindingInstallInterrupted: "findingTitleInterrupted", vfox.FindingPluginMissing: "findingTitlePluginMissing",
		vfox.FindingPluginIncompatible: "findingTitleIncompatible", vfox.FindingAliasDangling: "findingTitleAlias",
		vfox.FindingPathShadowed: "findingTitleShadowed", vfox.FindingPathUnusable: "findingTitleUnusable",
	}[finding.ID]
	switch {
	case key != "" && (finding.Sdk != "" || finding.ID == vfox.FindingPathUnusable):
		return tr(key, "name", findingSubject(finding))
	case finding.Message != "":
		return finding.Message
	}
	return finding.ID
}

// findingSeverity says how bad a finding is, as vfox ranks it.
func findingSeverity(severity string) string {
	switch severity {
	case "error":
		return tr("findingSeverityError")
	case "warn":
		return tr("findingSeverityWarning")
	case "info":
		return tr("findingSeverityNotice")
	}
	return severity
}

// findingSubject names what a finding is about: the SDK, with its version after an @.
func findingSubject(finding remote.DoctorFinding) string {
	switch {
	case finding.Sdk != "" && finding.Version != "":
		return finding.Sdk + "@" + finding.Version
	case finding.Sdk != "":
		return finding.Sdk
	}
	return finding.Version
}
