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
	"fmt"
	"io"
	"os"
	"strconv"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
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
		// The file may be the last export, which the person picked again: it is replaced whole, or left as it is, and never cut short by a
		// write that fails half way. A new file is for its owner only, and one that was there keeps the mode that its owner gave it.
		if err := atomicfile.WriteFile(path, data, atomicfile.Options{Perm: 0o600, KeepPerm: true}); err != nil {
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

// differenceNames are the messages that name what an import changes, by the name that the file gives it: the title of the row of
// the settings where there is one, and else a word of its own.
var differenceNames = map[string]string{
	"theme": "settingsTheme", "useSystemColor": "settingsSystemColor", "seedColor": "settingsColor", "motion": "settingsMotion",
	"language": "settingsLanguage", "railExpanded": "navExpand", "overviewList": "navOverview", "lightweight": "settingsLightweight",
	"editor": "settingsEditor", "updateMirror": "updateMirror", "searches": "backupSearches", "extraEnvironment": "settingsEnvironment",
	"projects": "navProjects", "ignoredFindings": "backupIgnored", "groups": "projectGroups",
}

// differenceChoices are the messages that say a value of a setting that is one of a few, by the value that the file has.
var differenceChoices = func() map[string]map[string]string {
	onOff := map[string]string{"true": "backupOn", "false": "backupOff"}
	return map[string]map[string]string{
		"theme":          {"system": "themeSystem", "light": "themeLight", "dark": "themeDark"},
		"motion":         {"system": "motionSystem", "full": "motionFull", "reduced": "motionReduced"},
		"language":       {"system": "languageSystem"},
		"overviewList":   {"true": "viewList", "false": "viewMap"},
		"useSystemColor": onOff, "railExpanded": onOff, "lightweight": onOff,
	}
}()

// differenceName says what an import changes as the page of the settings does, and as the file says it where the page has no word for it.
func (a *App) differenceName(field string) string {
	if key, ok := differenceNames[field]; ok {
		return a.T(key)
	}
	return field
}

// differenceValue says a value that an import sets as the page of the settings shows it: a colour as the #RRGGBB that the pickers of
// colours write, a choice by its words, and a switch as on or off. What the person typed is as it was typed.
func (a *App) differenceValue(field, value string) string {
	switch field {
	case "seedColor":
		// The file holds the colour as ARGB, of which the person knows the RGB.
		if argb, err := strconv.ParseUint(value, 16, 32); err == nil {
			return fmt.Sprintf("#%06X", argb&0xFFFFFF)
		}
	case "language":
		// The languages are called as they call themselves, as the page of the settings does.
		switch settings.LanguagePreference(value) {
		case settings.LanguageEnglish:
			return "English"
		case settings.LanguageSimplifiedChinese:
			return "简体中文"
		}
	}
	if key, ok := differenceChoices[field][value]; ok {
		return a.T(key)
	}
	return value
}

// differenceText is a change of an import in a line.
func (a *App) differenceText(d settings.Difference) string {
	field := a.differenceName(d.Field)
	switch {
	case d.Subject == "" || d.Was != "":
		what := field
		if d.Subject != "" {
			what += " " + d.Subject
		}
		return a.T("backupSet", "what", what, "was", dash(a.differenceValue(d.Field, d.Was)), "now", dash(a.differenceValue(d.Field, d.Now)))
	case d.Now == "":
		return a.T("backupAdded", "field", field, "subject", d.Subject)
	}
	return a.T("backupSet", "what", field+" "+d.Subject, "was", "—", "now", a.differenceValue(d.Field, d.Now))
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
	// These are what the settings were as the dialog opened, which the person judged: what is applied is worked out again from the
	// settings as they are by then (applyImport).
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
							a.applyImport(data)
						}}
					})
				},
			},
		}
	})
}

// applyImport imports data into the settings as they are now, and says so with the button that takes it back: it gives the settings
// back as they were, unless they changed since. The import is worked out inside the change, which is made on the settings that the
// change before it left: what another device changed while the dialog was open (a paired device, a host of SSH, a project) is still
// there, as the file asks for nothing of it. The button is shown before a failure to save is, as the settings are used all the same
// and a save that works later keeps them, so that the import can be taken back where it could not be written.
func (a *App) applyImport(data []byte) {
	var before, after settings.AppSettings
	var failure error
	a.workspace.Settings.Update(func(current settings.AppSettings) settings.AppSettings {
		before = current
		if after, failure = settings.Import(data, current); failure != nil {
			return current
		}
		return after
	})
	switch {
	case failure != nil:
		a.mustSee(a.T("backupNotExport"))
	case before.Equal(after):
		// What the file says is so already, as another device imported it while the dialog was open.
		a.notify(a.T("backupNothing"))
	default:
		a.env.ShowSnackbar(kit.Snack{Text: a.T("backupApplied"), Action: a.T("actionUndo"), OnAction: func() {
			changed := false
			a.updateSettings(func(current *settings.AppSettings) {
				// Whether they are those that the import left is asked where they are changed, not before it.
				if changed = !current.Equal(after); !changed {
					*current = before
				}
			})
			if changed {
				a.mustSee(a.T("undoChangedSince"))
			}
		}})
	}
	// A change that was not kept says so after the import does, and in its place (removeProject).
	a.settingsSaved()
}
