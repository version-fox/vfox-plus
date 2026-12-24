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

// The export and the import of the settings: a file with the preferences, the projects and their groups, which another
// computer reads, with what an import would change shown before it is applied (docs/en/dev/ui-spec.md#backup).

package ui

import (
	"io"
	"os"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// backupSection offers to write the settings to a file, and to read them from one.
func (a *App) backupSection(k kit.Ctx) {
	kit.GroupHeader(k, func() string { return a.T("backupTitle") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		wrap := a.wideSettingsWrap()
		return []kit.ListItemSpec{
			{
				ID: "backup-export", Title: a.T("backupExport"), Subtitle: a.T("backupExportHelp"), Leading: icon(k, "exportFile"), Wrap: wrap,
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "backup-export-button", Kind: kit.TonalButton, Label: a.T("backupExportAction"), OnClick: a.exportSettings}
					})
				},
			},
			{
				ID: "backup-import", Title: a.T("backupImport"), Subtitle: a.T("backupImportHelp"), Leading: icon(k, "importFile"), Wrap: wrap,
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "backup-import-button", Kind: kit.TonalButton, Label: a.T("backupImportAction"), OnClick: a.importSettings}
					})
				},
			},
		}
	})
}

// exportSettings asks where to write the settings, and writes them there.
func (a *App) exportSettings() {
	data, err := settings.Export(a.workspace.Settings.Settings())
	if err != nil {
		a.notify(a.describeError(err))
		return
	}
	a.choose(chooseOptions{
		Title: a.T("backupExport"), Initial: a.home() + string(os.PathSeparator) + "vfox-plus-settings.json", Save: true,
		FilterLabel: "JSON", Extensions: []string{"json"},
	}, func(path string) {
		if path == "" {
			return
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			a.mustSee(a.T("backupFailed", "reason", err.Error()))
			return
		}
		a.notify(a.T("backupExported", "path", path))
	})
}

// readExport reads the file of an export, at most as much as one can be.
func readExport(path string) ([]byte, error) {
	file, err := os.Open(path) //nolint:gosec // The file that the person chose.
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, settings.MaxExportSize+1))
	return data, err
}

// importSettings asks for a file of an export and shows what applying it would change.
func (a *App) importSettings() {
	a.choose(chooseOptions{Title: a.T("backupImport"), Initial: a.home(), FilterLabel: "JSON", Extensions: []string{"json"}}, func(path string) {
		if path == "" {
			return
		}
		data, err := readExport(path)
		if err != nil {
			a.mustSee(a.T("backupFailed", "reason", err.Error()))
			return
		}
		a.previewImport(data)
	})
}

// differenceText is a change of an import in a line.
func (a *App) differenceText(d settings.Difference) string {
	switch {
	case d.Subject == "" || d.Was != "":
		subject := d.Field
		if d.Subject != "" {
			subject += " " + d.Subject
		}
		return a.T("backupSet", "what", subject, "was", dash(d.Was), "now", dash(d.Now))
	case d.Now == "":
		return a.T("backupAdded", "field", d.Field, "subject", d.Subject)
	}
	return a.T("backupSet", "what", d.Field+" "+d.Subject, "was", "—", "now", d.Now)
}

// dash is text, or a dash for none.
func dash(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

// previewImport lists what the import of data would change and applies it where the person says so, which an Undo takes back.
func (a *App) previewImport(data []byte) {
	before := a.workspace.Settings.Settings()
	after, err := settings.Import(data, before)
	if err != nil {
		a.mustSee(a.T("backupNotExport"))
		return
	}
	differences := settings.Differences(before, after)
	a.env.ShowDialog("backup-import", func(k kit.Ctx, closeDialog func()) kit.DialogSpec {
		cs := k.Colors()
		return kit.DialogSpec{
			Icon: "importFile", TitleFunc: func() string { return a.T("backupPreviewTitle") }, MaxWidth: 640, Tall: len(differences) > 8,
			Content: func() {
				if len(differences) == 0 {
					kit.Label(k, func() string { return a.T("backupNothing") }, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
					return
				}
				mui.ScrollView().Style(s.Grow(1)).Children(func() {
					mui.Column().Style(s.Gap(gapXS)).Children(func() {
						// The lines come in one after another, the first eight (kit.Stagger), each from a little below its place. A line
						// follows the language, as the title does: it is a function, not the text of the moment that the dialog opened.
						for i, one := range differences {
							line := kit.Label(k, func() string { return a.differenceText(one) }, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable(), kit.Selectable())
							kit.Stagger(k, line, i).Key("difference" + itoa(i))
						}
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: closeDialog}
					})
				},
				func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "backup-apply", Kind: kit.FilledButton, Icon: "check", Label: a.T("backupApply"), Disabled: len(differences) == 0, OnClick: func() {
							closeDialog()
							a.applyImport(before, after)
						}}
					})
				},
			},
		}
	})
}

// applyImport makes the settings those of after, and says so with the button that takes it back: it gives the settings back
// as they were, unless they changed since.
func (a *App) applyImport(before, after settings.AppSettings) {
	if !a.updateSettings(func(current *settings.AppSettings) { *current = after }) {
		return
	}
	a.env.ShowSnackbar(kit.Snack{Text: a.T("backupApplied"), Action: a.T("actionUndo"), OnAction: func() {
		if !a.workspace.Settings.Settings().Equal(after) {
			a.mustSee(a.T("undoChangedSince"))
			return
		}
		a.updateSettings(func(current *settings.AppSettings) { *current = before })
	}})
}
