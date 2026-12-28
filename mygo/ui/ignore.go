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

// Ignoring a finding of `vfox doctor` (docs/en/dev/ui-spec.md#overview): the application remembers it and stops showing
// the finding until the person takes that back, with Undo or from the list of what is ignored. vfox is not asked to
// ignore anything, so that taking it back is free.

package ui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// healthOf is the report of vfox of the environment of model as it is shown: with what the person ignores marked as
// ignored.
func healthOf(model *state.EnvModel) resource[vfox.DoctorReport] {
	report := resourceOf(model.Doctor)
	if report.Has {
		report.Value, _ = model.Health()
	}
	return report
}

// canIgnore reports whether vfox can name the finding, as ignoring it asks for.
func canIgnore(finding vfox.DoctorFinding) bool { return vfox.RuleOf(finding).Valid() }

// ignoreFinding hides the finding in the environment of model, and says so with Undo.
func (a *App) ignoreFinding(model *state.EnvModel, finding vfox.DoctorFinding) {
	if !canIgnore(finding) {
		return
	}
	rule := model.IgnoreFinding(finding)
	a.healthChanged(model)
	a.env.ShowSnackbar(kit.Snack{
		Text: a.T("findingIgnored", "title", pages.FindingTitle(a.T, finding)), Action: a.T("actionUndo"),
		Kind: ignoredKind(model, rule), Where: a.elsewhere(model),
		OnAction: func() {
			model.RestoreFinding(rule)
			a.healthChanged(model)
		},
	})
}

// ignoredKind is the kind of the snack bar that says that the findings of rule were ignored in the environment of model,
// which goes once that is taken back another way.
func ignoredKind(model *state.EnvModel, rule vfox.IgnoreRule) string {
	return "ignored:" + model.ID() + ":" + rule.String()
}

// ignoringRules are the rules of the person that hide the finding; none for one that vfox itself ignores
// (diagnostics.ignore).
func ignoringRules(model *state.EnvModel, finding vfox.DoctorFinding) []vfox.IgnoreRule {
	return slices.DeleteFunc(model.IgnoreRules(), func(rule vfox.IgnoreRule) bool { return !rule.Matches(finding) })
}

// stopIgnoring takes back the rules of the person that hide the finding, and says that it is shown again.
func (a *App) stopIgnoring(model *state.EnvModel, finding vfox.DoctorFinding) {
	for _, rule := range ignoringRules(model, finding) {
		model.RestoreFinding(rule)
		a.env.DismissSnackbars(ignoredKind(model, rule))
	}
	a.healthChanged(model)
	a.notify(a.T("findingRestored", "title", pages.FindingTitle(a.T, finding)))
}

// healthChanged brings what shows the health of the environment of model up to date at once, which the state would tell
// the mirror a frame later, and says so where the settings could not keep it.
func (a *App) healthChanged(model *state.EnvModel) {
	em := a.mirror.env(model)
	keepHealth(em, model)
	// The notices read their sources a moment after they tell of a change.
	model.Notices.Refresh()
	em.keepNotices()
	a.settingsSaved()
}

// keepHealth brings the mirrored report of vfox up to date.
func keepHealth(e *envMirror, model *state.EnvModel) { e.doctor.Set(healthOf(model)) }

// ignoreButton is the icon button at the end of the row of a finding that ignores it. before runs first, as to give the
// keyboard focus to the next row; none for a finding that vfox cannot name.
func (a *App) ignoreButton(k kit.Ctx, model *state.EnvModel, finding vfox.DoctorFinding, before func()) {
	if !canIgnore(finding) {
		return
	}
	kit.IconButton(k, func() kit.IconButtonSpec {
		return kit.IconButtonSpec{
			ID: "ignore:" + findingID(finding), Icon: "ignoreFinding", Tooltip: a.T("findingIgnore"),
			Name: a.T("findingIgnoreNamed", "name", pages.FindingTitle(a.T, finding)),
			OnClick: func() {
				if before != nil {
					before()
				}
				a.ignoreFinding(model, finding)
			},
		}
	})
}

// ignoredFindings are the findings of the report of the environment of model that the person ignores, which a binding
// follows.
func (a *App) ignoredFindings(model *state.EnvModel) []vfox.DoctorFinding {
	report := a.mirror.env(model).doctor.Get().Value
	var ignored []vfox.DoctorFinding
	for _, finding := range report.Findings {
		if finding.Ignored {
			ignored = append(ignored, finding)
		}
	}
	return ignored
}

// ignoredSection says how many findings the person ignores, and lists them, folded, each with the button that takes the
// ignoring back; nothing where nothing is ignored.
func (a *App) ignoredSection(k kit.Ctx, model *state.EnvModel) {
	count := func() int { return len(a.ignoredFindings(model)) }
	open := a.pages.ignoredOpen
	mui.Show(func() bool { return count() > 0 }, func() {
		mui.Column().Style(s.Margin(gapS, 0, 0, 0), s.Gap(hairline)).Children(func() {
			mui.Row().Children(func() {
				button := kit.Button(k, func() kit.ButtonSpec {
					icon := "expandMore"
					if open.Get() {
						icon = "expandLess"
					}
					ignored := count()
					return kit.ButtonSpec{
						ID: "ignored-findings", Kind: kit.TextButton, Icon: icon, Label: a.T("findingsIgnored", "count", ignored),
						Count:   func() int { return ignored },
						OnClick: func() { open.Set(!open.Peek()) },
					}
				})
				kit.Discloses(button, open.Get, nil)
			})
			mui.Show(open.Get, func() {
				kit.ListGroup(k, func() []kit.ListItemSpec {
					var items []kit.ListItemSpec
					for _, finding := range a.ignoredFindings(model) {
						items = append(items, a.ignoredItem(k, model, finding))
					}
					return items
				})
			})
		})
	})
}

// ignoredItem is the row of a finding that is ignored: with the button that takes it back where the person ignores it,
// and, where vfox itself does (diagnostics.ignore), saying that it is not changed here.
func (a *App) ignoredItem(k kit.Ctx, model *state.EnvModel, finding vfox.DoctorFinding) kit.ListItemSpec {
	title := pages.FindingTitle(a.T, finding)
	item := kit.ListItemSpec{
		ID: "ignored:" + findingID(finding), Title: title, Subtitle: pages.FindingSubject(finding),
		Leading: icon(k, "ignoreFinding"), Wrap: !a.wideItems(),
		OnClick: func() { a.showFinding(model, finding) },
	}
	if len(ignoringRules(model, finding)) == 0 {
		item.Subtitle += " · " + a.T("configListReadOnly")
		return item
	}
	item.Trailing = func() {
		kit.Button(k, func() kit.ButtonSpec {
			return kit.ButtonSpec{
				ID: "restore:" + findingID(finding), Kind: kit.TextButton, Icon: "restoreFinding", Label: a.T("findingStopIgnoring"),
				Name:    a.T("findingStopIgnoring") + ": " + title,
				OnClick: func() { a.stopIgnoring(model, finding) },
			}
		})
	}
	return item
}
