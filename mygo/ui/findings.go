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

package ui

// What `vfox doctor` finds wrong, with what the application can do about each
// finding and what the finding says, such as how a version changed since vfox
// installed it (docs/en/dev/ui-spec.md#overview).

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// What a finding is called, how bad it is said to be, and what it is about are decided where the notices are told, for the
// desktop and the phone alike (pages.FindingTitle, pages.SeverityLabel, pages.FindingSubject): this file has what the desktop
// does about a finding, and the row of one is that of its notice (notices.go).

// findingBadge is how bad a finding is, as the badge of its avatar says it: the colour role and the icon, which the grey line
// under its title says in words.
func findingBadge(severity string) kit.Severity {
	switch severity {
	case "error":
		return kit.SeverityError
	case "warn":
		return kit.SeverityWarning
	case "info":
		return kit.SeverityNotice
	}
	return kit.SeverityNone
}

// findingID tells the findings apart.
func findingID(finding vfox.DoctorFinding) string {
	return finding.ID + ":" + finding.Sdk + "@" + finding.Version + ":" + finding.Message
}

// findingAction is the label of what the application can do about a finding and
// what does it, which asks first where it removes something; none for a finding
// that it can do nothing about.
func (a *App) findingAction(model *state.EnvModel, finding vfox.DoctorFinding) (string, func()) {
	if a.readOnly(model) {
		return "", nil
	}
	run := func() {
		command, err := model.Cli.FixCommand(finding)
		a.runIn(model, command, err)
	}
	ask := func(question confirmation) func() {
		question.OnConfirm = run
		return func() { a.confirm("fix", question) }
	}
	subject := pages.FindingSubject(finding)
	switch finding.Action() {
	case vfox.ActionReinstall:
		return a.T("versionReinstall"), ask(confirmation{
			Icon: "reinstall", Title: a.says("findingReinstallTitle", "name", subject), Body: a.says("findingReinstallBody"),
			ConfirmLabel: a.says("versionReinstall"), Destructive: true,
		})
	case vfox.ActionAdopt:
		return a.T("doctorAdopt"), run
	case vfox.ActionUnlink:
		// A link whose directory is gone points at nothing: taking it away loses nothing that a question would protect, and
		// there is no directory for an Undo to link to. It is done, and the task says so.
		return a.T("findingUnlink"), run
	case vfox.ActionInstall:
		return a.T("overviewInstall"), run
	case vfox.ActionAddPlugin:
		return a.T("systemAddPlugin"), run
	case vfox.ActionUnsetAlias:
		// Done at once, as the alias is unset from the options of its plugin: Undo writes back what it stood for.
		return a.T("findingUnsetAlias"), func() {
			alias := finding.AliasName()
			command, err := model.Cli.FixCommand(finding)
			a.runUndoably(model, command, err, a.T("aliasRemoved", "alias", alias), "", a.T("undoItemAlias", "name", finding.Sdk, "alias", alias), aliasTarget(model, finding.Sdk, alias))
		}
	}
	return "", nil
}

// showFinding shows what vfox says of a finding: its message, what changed since
// vfox installed or linked the version, and what vfox suggests, with what the
// application can do about it.
func (a *App) showFinding(model *state.EnvModel, finding vfox.DoctorFinding) {
	a.env.ShowDialog("finding", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		var actions []func()
		if canIgnore(finding) && !finding.Ignored {
			actions = append(actions, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{ID: "ignore", Kind: kit.TextButton, Icon: "ignoreFinding", Label: a.T("findingIgnore"), OnClick: func() {
						closeDialog()
						a.ignoreFinding(model, finding)
					}}
				})
			})
		}
		actions = append(actions, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "close", Kind: kit.TextButton, Label: a.T("actionClose"), OnClick: closeDialog}
			})
		})
		// Whether the application can do something about it is read as the dialog is made, and its label, which says itself in the
		// language of the window, is the button's to follow.
		if mui.Untrack(func() bool { _, run := a.findingAction(model, finding); return run != nil }) {
			actions = append(actions, func() {
				kit.Button(k, func() kit.ButtonSpec {
					label, run := a.findingAction(model, finding)
					return kit.ButtonSpec{ID: "fix", Kind: kit.FilledButton, Label: label, OnClick: func() {
						closeDialog()
						run()
					}}
				})
			})
		}
		title := finding.Message
		if title == "" {
			title = finding.ID
		}
		return kit.DialogSpec{
			Icon: "health", Title: pages.FindingSubject(finding), MaxWidth: 560,
			Content: func() {
				// The text of the dialog starts where the titles of its groups do.
				kit.Label(k, title, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable()).Style(s.Margin(0, gapL))
				if canIgnore(finding) && !finding.Ignored {
					kit.Label(k, func() string { return a.T("findingIgnoreHelp") }, kit.Type(kit.BodySmall), cs.OnSurfaceVariant,
						kit.Breakable()).Style(s.Margin(gapS, gapL, 0, gapL))
				}
				if changes := finding.Changes(); len(changes) > 0 {
					kit.GroupHeader(k, func() string { return a.T("findingChanges") }, nil)
					for i, change := range changes {
						kit.Label(k, func() string { return a.T("findingChange", "fact", change.Fact, "was", change.Was, "now", change.Now) },
							kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Monospace(), kit.Breakable(), kit.Selectable()).
							Key("change" + itoa(i)).Style(s.Margin(gapXS, gapL, 0, gapL))
					}
				}
				if len(finding.Hints) > 0 || len(finding.Fix) > 0 {
					kit.GroupHeader(k, func() string { return a.T("findingHints") }, nil)
					for i, hint := range finding.Hints {
						kit.Label(k, hint, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable()).Key("hint" + itoa(i)).
							Style(s.Margin(gapXS, gapL, 0, gapL))
					}
					for i, fix := range finding.Fix {
						a.commandCard(k, "fix"+itoa(i), fix).Style(s.Margin(gapS, 0, 0, 0))
					}
				}
			},
			Actions: actions,
		}
	})
}

// findingTags is the tag of a version that vfox finds wrong, by its first
// finding: that it changed since it was installed or linked, or how bad it is. A binding follows it.
func (a *App) findingTags(model *state.EnvModel, sdk, version string) []kit.TagSpec {
	finding, ok := a.versionFinding(model, sdk, version)
	if !ok {
		return nil
	}
	label := a.T("driftTag")
	if finding.ID != vfox.FindingDrift {
		label = pages.SeverityLabel(a.T, finding.Severity)
	}
	return []kit.TagSpec{{Label: label, Icon: "warning"}}
}

// versionFinding is the first finding of a version, which its menu shows. A binding follows it.
func (a *App) versionFinding(model *state.EnvModel, sdk, version string) (vfox.DoctorFinding, bool) {
	findings := a.findingsOf(model, sdk, version)
	if len(findings) == 0 {
		return vfox.DoctorFinding{}, false
	}
	return findings[0], true
}

// findingMenu is the entry of the menu of a version that shows its finding.
func (a *App) findingMenu(model *state.EnvModel, sdk, version string) []kit.MenuItem {
	finding, ok := a.versionFinding(model, sdk, version)
	if !ok {
		return nil
	}
	return []kit.MenuItem{{Label: a.T("findingDetails"), Icon: "health", OnClick: func() { a.showFinding(model, finding) }}}
}

// whichLine says which program a shell runs for the commands of the plugin where it is not the one of vfox: the file that is first
// on the PATH, as `vfox doctor` found it (path.shadowed). It is nothing where nothing hides them.
func (a *App) whichLine(k kit.Ctx, d *detailState) {
	shadow := func() (vfox.Shadow, bool) { return a.mirror.env(d.model).doctor.Get().Value.Shadowing(d.name) }
	mui.Show(func() bool { _, ok := shadow(); return ok }, func() {
		kit.Label(k, func() string {
			found, _ := shadow()
			return a.T("sdkWhichShadowed", "commands", found.Commands, "path", found.Winner, "version", found.Version)
		}, kit.Type(kit.BodyMedium), k.Colors().Error, kit.Breakable(), kit.Selectable()).Style(s.Margin(gapS, 0, 0, 0))
	})
}
