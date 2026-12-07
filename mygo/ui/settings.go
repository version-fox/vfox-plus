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

import (
	"maps"
	"slices"
	"strings"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// seedColors are the accent colours to choose from.
var seedColors = []uint32{
	settings.DefaultSeedColor, 0xFFD9473B, 0xFFC2407A, 0xFF7E57C2, 0xFF3F6FD8, 0xFF0B8A9A, 0xFF3E8E41, 0xFF8D7B1E,
}

// The keys of the vfox configuration that the settings page edits.
const (
	keyProxyEnable       = "proxy.enable"
	keyProxyURL          = "proxy.url"
	keyRegistry          = "registry.address"
	keyStorage           = "storage.sdkPath"
	keyLegacyEnable      = "legacyVersionFile.enable"
	keyLegacyStrategy    = "legacyVersionFile.strategy"
	keyCache             = "cache.availableHookDuration"
	keyHTTPTimeout       = "plugin.http.timeout"
	keyDownloadTimeout   = "plugin.http.downloadTimeout"
	keyGitignore         = "gitignore.enable"
	keyDiagnosticsOnUse  = "diagnostics.onUse"
	keyDiagnosticsIgnore = "diagnostics.ignore"
	keyPathMode          = "path.mode"
	keyPathPreserve      = "path.preserve"
	keyAliases           = "aliases"
)

var knownConfigKeys = map[string]bool{
	keyProxyEnable: true, keyProxyURL: true, keyRegistry: true, keyStorage: true, keyLegacyEnable: true,
	keyLegacyStrategy: true, keyCache: true, keyHTTPTimeout: true, keyDownloadTimeout: true, keyGitignore: true,
	keyDiagnosticsOnUse: true, keyDiagnosticsIgnore: true, keyPathMode: true, keyPathPreserve: true, keyAliases: true,
}

// settingsPage holds the preferences of the application and the configuration of
// vfox.
func (a *App) settingsPage(k kit.Ctx) {
	// The version and the vfox configuration below need vfox; probing starts
	// here when the user opens Settings, off the drawing goroutine.
	model := a.model()
	if model.Vfox.Availability() == state.VfoxUnknown {
		go model.Vfox.EnsureChecked()
	}
	kit.Pane(k, func() {
		if !a.pages.configRequested && model.Vfox.Availability().Usable() {
			a.pages.configRequested = true
			model.VfoxConfig.Load()
		}
		mui.Scroll(k.Context).Grow(1).Children(func() {
			kit.PageHeader(k, a.T("navSettings"), "", nil)
			kit.ContentWidth(k, 840, func() {
				mui.Column(k.Context).Padding(0, gapXL, gapXXL, gapXL).Children(func() {
					a.appearanceSection(k)
					a.webSection(k)
					a.sshSection(k)
					a.vfoxSection(k)
					a.updateSection(k)
					a.configSection(k)
					a.aboutSection(k)
				})
			})
		})
	}).Grow(1)
}

// updateSettings changes the settings, and tells the person when they could not be
// saved, and why. It reports whether they were, for what says that they are.
func (a *App) updateSettings(change func(s *settings.AppSettings)) bool {
	a.workspace.Settings.Update(func(s settings.AppSettings) settings.AppSettings {
		change(&s)
		return s
	})
	return a.settingsSaved()
}

// updatePreference changes the settings of the environment of model, and tells the person
// when they could not be saved, and why, as updateSettings does.
func (a *App) updatePreference(model *state.EnvModel, change func(settings.EnvironmentSettings) settings.EnvironmentSettings) {
	model.UpdatePreference(change)
	a.settingsSaved()
}

// settingsSaved reports whether the file of the settings holds them as they are, and
// tells the person when it does not, and why: a change is used until the
// application ends all the same, and the next save that works writes it.
func (a *App) settingsSaved() bool {
	err := a.workspace.Settings.SaveError()
	if err != nil {
		a.notify(a.T("settingsNotSaved", "reason", describeError(err)))
	}
	return err == nil
}

// icon is the leading icon of an item of a list.
func icon(k kit.Ctx, name string) func(mui.Color) {
	return func(foreground mui.Color) { kit.Icon(k, name, 24, foreground, 0) }
}

// blank is the leading space of an item that has no icon, which aligns its text
// with the others.
func blank(k kit.Ctx) func(mui.Color) {
	return func(mui.Color) { kit.Gap(k, 24, 0) }
}

func (a *App) appearanceSection(k kit.Ctx) {
	current := a.workspace.Settings.Settings()
	items := []kit.ListItemSpec{
		{
			ID: "theme", Title: a.T("settingsTheme"), Leading: icon(k, "darkMode"), Wrap: a.wideSettingsWrap(k),
			Trailing: func() {
				kit.ButtonGroup(k, kit.ButtonGroupSpec{
					ID: "theme-group", Selected: string(current.Theme),
					OnSelect: func(value string) {
						a.updateSettings(func(s *settings.AppSettings) { s.Theme = settings.ThemePreference(value) })
					},
					Segments: []kit.Segment{
						{Value: string(settings.ThemeSystem), Label: a.T("themeSystem"), Icon: "systemMode"},
						{Value: string(settings.ThemeLight), Label: a.T("themeLight"), Icon: "lightMode"},
						{Value: string(settings.ThemeDark), Label: a.T("themeDark"), Icon: "darkMode"},
					},
					MaxWidth: a.settingsContentWidth(k), Collapse: true,
				})
			},
		},
		{
			ID: "motion", Title: a.T("settingsMotion"), Leading: icon(k, "motion"), Wrap: a.wideSettingsWrap(k),
			Trailing: func() {
				kit.ButtonGroup(k, kit.ButtonGroupSpec{
					ID: "motion-group", Selected: string(current.Motion),
					OnSelect: func(value string) {
						a.updateSettings(func(s *settings.AppSettings) { s.Motion = settings.MotionPreference(value) })
					},
					Segments: []kit.Segment{
						{Value: string(settings.MotionSystem), Label: a.T("motionSystem")},
						{Value: string(settings.MotionFull), Label: a.T("motionFull")},
						{Value: string(settings.MotionReduced), Label: a.T("motionReduced")},
					},
					MaxWidth: a.settingsContentWidth(k), Collapse: true,
				})
			},
		},
		{
			ID: "system-color", Title: a.T("settingsSystemColor"), Leading: icon(k, "palette"),
			Trailing: func() {
				kit.Switch(k, kit.SwitchSpec{
					ID: "system-color-switch", On: current.UseSystemColor, Label: a.T("settingsSystemColor"),
					OnChange: func(on bool) { a.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = on }) },
				})
			},
			OnClick: func() {
				a.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = !s.UseSystemColor })
			},
		},
		{
			ID: "color", Title: a.T("settingsColor"), Leading: blank(k),
			SubtitleWidget: func(mui.Color) {
				mui.Row(k.Context).Wrap().Gap(gapS).Margin(gapS, 0, 0, 0).Children(func() {
					for i, seed := range seedColors {
						kit.ColorSwatch(k, kit.SwatchSpec{
							ID: "swatch" + itoa(i), Seed: seed, Label: a.T("settingsColorOption", "index", i+1),
							Selected: !current.UseSystemColor && current.SeedColor == seed,
							OnClick: func() {
								a.updateSettings(func(s *settings.AppSettings) { s.SeedColor, s.UseSystemColor = seed, false })
							},
						})
					}
				})
			},
		},
		{
			ID: "language", Title: a.T("settingsLanguage"), Leading: icon(k, "language"), Wrap: a.wideSettingsWrap(k),
			Trailing: func() {
				kit.ButtonGroup(k, kit.ButtonGroupSpec{
					ID: "language-group", Selected: string(current.Language),
					OnSelect: func(value string) {
						a.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguagePreference(value) })
					},
					Segments: []kit.Segment{
						{Value: string(settings.LanguageSystem), Label: a.T("languageSystem")},
						// Language names are always shown in their own language.
						{Value: string(settings.LanguageEnglish), Label: "English"},
						{Value: string(settings.LanguageSimplifiedChinese), Label: "简体中文"},
					},
					MaxWidth: a.settingsContentWidth(k), Collapse: true,
				})
			},
		},
	}
	kit.GroupHeader(k, a.T("settingsAppearance"), nil)
	kit.ListGroup(k, items...)
}

// scaled is a width in dp that follows the text scale of the system: what holds text is as wide as the text that it
// holds.
func scaled(k kit.Ctx, width float32) float32 { return width * k.Env.Theme.TextScale }

// settingsPageWidth is the width in dp of the content of the settings, at most 840, and settingsItemWidth the width of an
// item in it: the content less the space around the items.
func (a *App) settingsPageWidth(k kit.Ctx) float32 { return min(a.pageWidth(k), 840) }
func (a *App) settingsItemWidth(k kit.Ctx) float32 { return a.settingsPageWidth(k) - 2*gapXL }

// settingsContentWidth is the width in dp that what is under the text of an item of the settings can have: the item less
// its padding and the icon that it starts with.
func (a *App) settingsContentWidth(k kit.Ctx) float32 {
	return a.settingsItemWidth(k) - 2*gapL - 40
}

// environmentWidth is the width in dp of the field of the environment variables and of what is above and under it: the
// example in it, of 53 characters, is in one line.
const environmentWidth = 480

// wideSettingsWrap tells whether the buttons at the end of the items of the
// settings move under their text: the items are as wide as the content of the
// page less the space around them, and the content is 840 dp at most.
func (a *App) wideSettingsWrap(k kit.Ctx) bool {
	return a.settingsItemWidth(k) < a.wrapItemWidth()
}

// followEnvironment keeps the field of the environment variables with those that are stored,
// which are saved as a whole: the options of a plugin, another device and a dialog change them
// too, and a field that kept what it was filled with would take what they set away again on Save.
// What the person typed and has not saved stays, and what changed elsewhere is added to it.
func (a *App) followEnvironment() {
	stored := a.model().Preference().ExtraEnvironment
	switch {
	case !a.pages.environmentReady:
		a.pages.environmentReady = true
		a.pages.environmentText = settings.FormatEnvironmentLines(stored)
	case maps.Equal(stored, a.pages.environmentStored):
		return
	default:
		a.pages.environmentText = mergeEnvironment(a.pages.environmentText, a.pages.environmentStored, stored)
	}
	a.pages.environmentStored = maps.Clone(stored)
}

// mergeEnvironment is the text of the field of the environment variables once the stored ones
// changed from before to after: that of after where the field still said what was stored, and
// otherwise the text of the person with each variable that changed elsewhere added to it, changed
// in it or taken out of it, except those that they changed themselves. Their other lines stay as
// they typed them, comments and lines that are no variable yet among them.
func mergeEnvironment(text string, before, after map[string]string) string {
	if text == settings.FormatEnvironmentLines(before) {
		return settings.FormatEnvironmentLines(after)
	}
	typed := settings.ParseEnvironmentLines(text).Variables
	keys := slices.Collect(maps.Keys(before))
	for key := range after {
		if _, ok := before[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	lines := strings.Split(text, "\n")
	for _, key := range keys {
		old, had := before[key]
		now, has := after[key]
		mine, set := typed[key]
		if had == has && old == now || set != had || mine != old {
			continue // Nothing changed elsewhere, or the person changed it too.
		}
		defines := func(line string) bool {
			_, ok := settings.ParseEnvironmentLines(line).Variables[key]
			return ok
		}
		at := slices.IndexFunc(lines, defines)
		lines = slices.DeleteFunc(lines, defines)
		if !has {
			continue
		}
		if at < 0 {
			// One that the text had not goes after its last line.
			at = len(lines)
			for at > 0 && strings.TrimSpace(lines[at-1]) == "" {
				at--
			}
		}
		lines = slices.Insert(lines, at, key+"="+now)
	}
	return strings.Join(lines, "\n")
}

func (a *App) vfoxSection(k kit.Ctx) {
	cs := k.Colors()
	model := a.model()
	controller := model.Vfox
	executable, hasExecutable := controller.Executable()
	if !hasExecutable {
		executable = "vfox"
	}
	source := a.T("settingsExecutableMissing")
	if hasExecutable {
		source = a.T("settingsExecutableDetected")
		if controller.IsCustomExecutable() {
			source = a.T("settingsExecutableCustom")
		}
	}
	parts := []string{executable, source}
	if version, ok := controller.Version(); ok {
		parts = append(parts, a.T("settingsVfoxVersion", "version", version))
	}
	a.followEnvironment()
	items := []kit.ListItemSpec{
		{
			ID: "executable", Title: a.T("settingsExecutable"), Subtitle: strings.Join(parts, " · "), Wrap: a.wideSettingsWrap(k),
			Leading: icon(k, "terminal"),
			Trailing: func() {
				mui.Row(k.Context).Gap(gapXS).Children(func() {
					if controller.Checking() {
						kit.LoadingIndicator(k, kit.LoadingSpec{ID: "checking", Size: 36})
					} else if controller.IsCustomExecutable() {
						kit.IconButton(k, kit.IconButtonSpec{
							ID: "detect", Icon: "refresh", Tooltip: a.T("settingsExecutableDetect"),
							OnClick: func() { a.setExecutable(model, "") },
						})
					}
					if model.Local() {
						kit.Button(k, kit.ButtonSpec{ID: "browse", Kind: kit.TonalButton, Label: a.T("actionBrowse"), OnClick: a.locateVfox})
						return
					}
					kit.Button(k, kit.ButtonSpec{
						ID: "change-executable", Kind: kit.TonalButton, Label: a.T("environmentExecutableChange"),
						OnClick: func() { a.askExecutable(model) },
					})
				})
			},
		},
		{
			ID: "environment", Title: a.T("settingsEnvironment"), Leading: icon(k, "environment"),
			SubtitleWidget: func(mui.Color) {
				// The field has a width of its own: it was as wide as the line of help above it, and got narrower when the
				// line did.
				mui.Column(k.Context).Width(min(scaled(k, environmentWidth), a.settingsContentWidth(k))).Margin(gapS, 0, 0, 0).Children(func() {
					kit.Label(k, a.T("settingsEnvironmentHelp"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant)
					kit.TextField(k, kit.TextFieldSpec{
						ID: "environment", Text: &a.pages.environmentText, Lines: 3, MaxLines: 8, Monospace: true,
						Hint: "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node", Error: a.pages.environmentError,
					}).Margin(gapM, 0, 0, 0)
					kit.Button(k, kit.ButtonSpec{
						ID: "save-environment", Kind: kit.FilledButton, Label: a.T("actionSave"),
						OnClick: func() { a.saveEnvironment(a.pages.environmentText) },
					}).AlignSelf(mui.End).Margin(gapS, 0, 0, 0)
				})
			},
		},
	}
	heading := a.T("settingsVfox")
	if !model.Local() {
		heading = a.T("environmentSettingsHeader", "name", a.environmentName(a.environmentInfo(model)))
	}
	kit.GroupHeader(k, heading, nil)
	kit.ListGroup(k, items...)
}

// setExecutable sets the path of vfox in the environment of model, empty to detect
// it.
func (a *App) setExecutable(model *state.EnvModel, path string) {
	a.updatePreference(model, func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.VfoxExecutable = path
		return current
	})
}

// updateSection checks for new releases of vfox-plus and downloads the
// package for this platform, from GitHub or through the mirror prefix.
func (a *App) updateSection(k kit.Ctx) {
	a.followUpdateMirror()
	status, action := a.updateStatus(k)
	items := []kit.ListItemSpec{
		{
			ID: "update-status", Title: a.T("updateCurrent", "version", Version), Subtitle: status,
			Leading: icon(k, "update"), Wrap: a.wideSettingsWrap(k),
			Trailing: action,
		},
	}
	if a.pages.updatePath != "" {
		path := a.pages.updatePath
		items = append(items, kit.ListItemSpec{
			ID: "update-path", Title: a.T("updateDownloaded", "path", path),
			Leading: blank(k), Wrap: a.wideSettingsWrap(k),
			Trailing: func() {
				kit.Button(k, kit.ButtonSpec{
					ID: "copy-path", Kind: kit.TextButton, Label: a.T("actionCopy"),
					OnClick: func() { a.copy(path); a.notify(a.T("actionCopied")) },
				})
			},
		})
	}
	items = append(items, kit.ListItemSpec{
		ID: "update-mirror", Title: a.T("updateMirror"), Subtitle: a.T("updateMirrorHelp"),
		Leading: blank(k), Wrap: a.wideSettingsWrap(k),
		Trailing: func() {
			kit.TextField(k, kit.TextFieldSpec{
				ID: "update-mirror-field", Hint: "https://gh-proxy.org/", Text: &a.pages.updateMirrorText,
				Monospace: true, OnSubmit: a.keepUpdateMirror, OnBlur: a.keepUpdateMirror,
			}).Width(min(scaled(k, 300), a.settingsContentWidth(k)))
		},
	})
	kit.GroupHeader(k, a.T("updateTitle"), nil)
	kit.ListGroup(k, items...)
}

// followUpdateMirror keeps the field of the mirror with the one of the settings, also when it
// changed elsewhere, as the field of the port is.
func (a *App) followUpdateMirror() {
	a.updateMirrorInitial()
	if stored := a.workspace.Settings.Settings().UpdateMirror; stored != a.pages.updateMirrorSeen {
		a.pages.updateMirrorSeen, a.pages.updateMirrorText = stored, stored
	}
}

// keepUpdateMirror saves the mirror when its field is submitted or left, where the person
// changed it, or where the settings could not be saved, which is then tried again.
func (a *App) keepUpdateMirror(text string) {
	if value := strings.TrimSpace(text); value != a.workspace.Settings.Settings().UpdateMirror || a.workspace.Settings.SaveError() != nil {
		a.saveUpdateMirror(value)
	}
}

// updateStatus is the subtitle of the update row and its trailing action:
// check, download, open releases, or progress.
func (a *App) updateStatus(k kit.Ctx) (string, func()) {
	switch {
	case a.pages.updateChecking:
		return a.T("updateChecking"), func() {
			kit.LoadingIndicator(k, kit.LoadingSpec{ID: "update-checking", Size: 36})
		}
	case a.pages.updateDownloading:
		return a.T("updateDownloading"), func() {
			kit.LoadingIndicator(k, kit.LoadingSpec{ID: "update-downloading", Size: 36})
		}
	case a.pages.updateError != "":
		err := a.pages.updateError
		return err, func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "update-check", Kind: kit.TonalButton, Label: a.T("updateCheck"),
				OnClick: func() { a.checkUpdate(false) },
			})
		}
	case a.pages.updateHasRelease && a.pages.updateRelease.NewerThan(Version):
		release := a.pages.updateRelease
		subtitle := a.T("updateAvailable", "version", release.Version())
		return subtitle, func() {
			mui.Row(k.Context).Gap(gapXS).Children(func() {
				if _, ok := platformAsset(release); ok {
					kit.Button(k, kit.ButtonSpec{
						ID: "update-download", Kind: kit.FilledButton, Label: a.T("updateDownload"),
						OnClick: func() { a.downloadUpdate() },
					})
				}
				kit.Button(k, kit.ButtonSpec{
					ID: "update-releases", Kind: kit.TextButton, Label: a.T("updateOpenReleases"),
					OnClick: func() { a.openURL(release.Page) },
				})
			})
		}
	case a.pages.updateChecked:
		return a.T("updateUpToDate"), func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "update-check", Kind: kit.TextButton, Label: a.T("updateCheck"),
				OnClick: func() { a.checkUpdate(false) },
			})
		}
	default:
		return "", func() {
			kit.Button(k, kit.ButtonSpec{
				ID: "update-check", Kind: kit.TonalButton, Label: a.T("updateCheck"),
				OnClick: func() { a.checkUpdate(false) },
			})
		}
	}
}

// saveEnvironment stores the environment variables that vfox runs with.
func (a *App) saveEnvironment(text string) {
	parsed := settings.ParseEnvironmentLines(text)
	if len(parsed.InvalidLines) > 0 {
		lines := make([]string, len(parsed.InvalidLines))
		for i, line := range parsed.InvalidLines {
			lines[i] = itoa(line)
		}
		a.pages.environmentError = a.T("settingsEnvironmentInvalid", "count", len(lines), "lines", strings.Join(lines, ", "))
		return
	}
	a.pages.environmentError = ""
	a.model().UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment = parsed.Variables
		return current
	})
	if a.settingsSaved() {
		a.notify(a.T("settingsSaved"))
	}
}

// configSection edits the configuration of vfox, key by key.
func (a *App) configSection(k kit.Ctx) {
	cs := k.Colors()
	config := a.model().VfoxConfig
	kit.GroupHeader(k, a.T("settingsVfoxConfig"), nil)
	kit.Label(k, a.T("settingsVfoxConfigHelp"), kit.Type(kit.BodySmall), cs.OnSurfaceVariant).Margin(0, 0, gapM, gapL)
	switch {
	case !a.model().Vfox.Availability().Usable():
	case !config.HasValue():
		mui.Column(k.Context).Height(240).Children(func() {
			a.loadingOrError(k, a.T("settingsVfoxConfigError"), config.Error(), func() { config.Load() })
		})
	default:
		var other []kit.ListItemSpec
		entries, _ := config.Value()
		for _, entry := range entries {
			if !knownConfigKeys[entry.Key] {
				other = append(other, a.configText(k, entry.Key, entry.Key, "", "", "", false))
			}
		}
		kit.ListGroup(k,
			a.configSwitch(k, keyProxyEnable, "proxy", a.T("configProxyEnable"), ""),
			a.configText(k, keyProxyURL, a.T("configProxyUrl"), "", "", "http://127.0.0.1:7890", false),
			a.configText(k, keyRegistry, a.T("configRegistry"), "registry", "", a.T("configRegistryHint"), false),
			a.configText(k, keyStorage, a.T("configStorage"), "storage", "", a.T("configStorageHint"), true),
		).Margin(0, 0, gapL, 0)
		kit.ListGroup(k,
			a.configSwitch(k, keyLegacyEnable, "legacyFiles", a.T("configLegacyEnable"), ""),
			a.configChoice(k, keyLegacyStrategy, a.T("configLegacyStrategy"), []kit.Choice{
				{Value: "specified", Label: a.T("strategySpecified")},
				{Value: "latest_installed", Label: a.T("strategyLatestInstalled")},
				{Value: "latest_available", Label: a.T("strategyLatestAvailable")},
			}),
			a.configSwitch(k, keyGitignore, "gitignore", a.T("configGitignore"), a.T("configGitignoreHelp")),
		).Margin(0, 0, gapL, 0)
		kit.ListGroup(k,
			a.configChoice(k, keyPathMode, a.T("configPathMode"), []kit.Choice{
				{Value: "legacy", Label: a.T("pathModeLegacy")},
				{Value: "baseline", Label: a.T("pathModeBaseline")},
				{Value: "aggressive", Label: a.T("pathModeAggressive")},
			}),
			a.configText(k, keyPathPreserve, a.T("configPathPreserve"), "", a.T("configPathPreserveHelp"), `["/opt/corp/bin"]`, false),
			a.configSwitch(k, keyDiagnosticsOnUse, "diagnostics", a.T("configDiagnosticsOnUse"), a.T("configDiagnosticsOnUseHelp")),
			a.configText(k, keyDiagnosticsIgnore, a.T("configDiagnosticsIgnore"), "", "", `["sdk.drift:flutter@3.47.0"]`, false),
		).Margin(0, 0, gapL, 0)
		kit.ListGroup(k,
			a.configText(k, keyCache, a.T("configCache"), "cache", a.T("configCacheHelp"), "12h", false),
			a.configText(k, keyHTTPTimeout, a.T("configHttpTimeout"), "timeout", a.T("configTimeoutHelp"), "30s", false),
			a.configText(k, keyDownloadTimeout, a.T("configDownloadTimeout"), "", a.T("configTimeoutHelp"), "30m", false),
		)
		if len(other) > 0 {
			kit.GroupHeader(k, a.T("configOther"), nil)
			kit.ListGroup(k, other...)
		}
	}
}

// saveConfig stores a vfox configuration value in the background, says whether that worked,
// and calls failed, if there is one, when it did not.
func (a *App) saveConfig(save func() error, failed func()) {
	go func() {
		err := save()
		a.post(func() {
			if err != nil {
				a.notify(describeError(err))
				if failed != nil {
					failed()
				}
				return
			}
			a.notify(a.T("settingsSaved"))
		})
	}()
}

func (a *App) configSwitch(k kit.Ctx, key, iconName, title, subtitle string) kit.ListItemSpec {
	config := a.model().VfoxConfig
	value, _ := config.ValueFor(key)
	on := value == "true"
	saving := config.IsSaving(key)
	toggle := func() {
		a.saveConfig(func() error { return config.Set(key, boolText(!on)) }, nil)
	}
	item := kit.ListItemSpec{
		ID: key, Title: title, Subtitle: subtitle,
		Leading: func(foreground mui.Color) {
			if iconName == "" {
				kit.Gap(k, 24, 0)
				return
			}
			kit.Icon(k, iconName, 24, foreground, 0)
		},
		Trailing: func() {
			kit.Switch(k, kit.SwitchSpec{ID: key + ".switch", On: on, Label: title, Disabled: saving, OnChange: func(bool) { toggle() }})
		},
	}
	if !saving {
		item.OnClick = toggle
	}
	return item
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func (a *App) configChoice(k kit.Ctx, key, title string, choices []kit.Choice) kit.ListItemSpec {
	config := a.model().VfoxConfig
	value, _ := config.ValueFor(key)
	return kit.ListItemSpec{
		ID: key, Title: title, Wrap: a.wideSettingsWrap(k),
		Leading: blank(k),
		Trailing: func() {
			kit.Dropdown(k, kit.DropdownSpec{
				ID: key + ".dropdown", Value: value, Choices: choices, Disabled: config.IsSaving(key),
				OnSelect: func(selection string) {
					a.saveConfig(func() error { return config.Set(key, selection) }, nil)
				},
			})
		},
	}
}

// configField is what a text field of the configuration remembers: the value of
// the key that the field shows, the one that was saved last, and the text.
type configField struct {
	stored, saved, text string
	known               bool
}

// configFor is what the text field of the key remembers.
func (a *App) configFor(key string) *configField {
	if a.pages.configFields == nil {
		a.pages.configFields = make(map[string]*configField)
	}
	field, ok := a.pages.configFields[key]
	if !ok {
		field = &configField{}
		a.pages.configFields[key] = field
	}
	return field
}

// configText is a text field for a value of the vfox configuration, saved when the
// user presses Enter or leaves the field; an empty field resets the key.
func (a *App) configText(k kit.Ctx, key, title, iconName, help, hint string, pickDirectory bool) kit.ListItemSpec {
	model := a.model()
	config := model.VfoxConfig
	if config.IsList(key) {
		return a.configList(k, key, title, iconName)
	}
	memory := a.configFor(key)
	stored, _ := config.ValueFor(key)
	if !memory.known || stored != memory.stored {
		memory.stored, memory.saved, memory.text, memory.known = stored, stored, stored, true
	}
	save := func(text string) {
		value := strings.TrimSpace(text)
		// Submitting and then leaving the field must not save twice.
		if value == memory.saved {
			return
		}
		memory.saved = value
		a.saveConfig(func() error {
			if value == "" {
				return config.Reset(key)
			}
			return config.Set(key, value)
		}, func() {
			// vfox kept what it had, which the field says again, unless the person has typed on,
			// and the value that it refused can be submitted again.
			if memory.saved == value {
				memory.saved = memory.stored
			}
			if strings.TrimSpace(memory.text) == value {
				memory.text = memory.stored
			}
		})
	}
	return kit.ListItemSpec{
		ID: key, Title: title, Subtitle: help, Wrap: a.wideSettingsWrap(k),
		Leading: func(foreground mui.Color) {
			if iconName == "" {
				kit.Gap(k, 24, 0)
				return
			}
			kit.Icon(k, iconName, 24, foreground, 0)
		},
		Trailing: func() {
			kit.TextField(k, kit.TextFieldSpec{
				ID: key + ".field", Hint: hint, Text: &memory.text, Dense: true, Disabled: config.IsSaving(key),
				OnSubmit: save, OnBlur: save,
				Trailing: func() {
					switch {
					case pickDirectory && canBrowse(model):
						kit.IconButton(k, kit.IconButtonSpec{ID: key + ".browse", Icon: "folder", Tooltip: a.T("actionBrowse"), Size: 32, OnClick: func() {
							a.choosePath(model, chooseOptions{Title: title, Initial: stored, Directory: true}, func(path string) {
								memory.text = path
								save(path)
							}, func() { a.notify(a.T("environmentPathHidden", "name", a.environmentName(a.environmentInfo(model)))) })
						}})
					case stored != "":
						kit.IconButton(k, kit.IconButtonSpec{ID: key + ".reset", Icon: "close", Tooltip: a.T("actionReset"), Size: 32, OnClick: func() {
							memory.text = ""
							save("")
						}})
					}
				},
			}).Width(min(scaled(k, 300), a.settingsContentWidth(k)))
		},
	}
}

// configList is a value of the vfox configuration that holds a list, which `vfox
// config` cannot set: it is shown as it is, and can be reset.
func (a *App) configList(k kit.Ctx, key, title, iconName string) kit.ListItemSpec {
	config := a.model().VfoxConfig
	value, _ := config.ValueFor(key)
	subtitle := a.T("configListReadOnly")
	if value != "" && value != "[]" {
		subtitle = value + "\n" + subtitle
	}
	item := kit.ListItemSpec{
		ID: key, Title: title, Subtitle: subtitle, SubtitleLines: 4, Wrap: a.wideSettingsWrap(k),
		Leading: func(foreground mui.Color) {
			if iconName == "" {
				kit.Gap(k, 24, 0)
				return
			}
			kit.Icon(k, iconName, 24, foreground, 0)
		},
	}
	if value != "" && value != "[]" {
		item.Trailing = func() {
			kit.Button(k, kit.ButtonSpec{
				ID: key + ".reset", Kind: kit.TextButton, Label: a.T("actionReset"), Disabled: config.IsSaving(key),
				OnClick: func() { a.saveConfig(func() error { return config.Reset(key) }, nil) },
			})
		}
	}
	return item
}

func (a *App) aboutSection(k kit.Ctx) {
	cs := k.Colors()
	open := func(link string) func() { return func() { a.openURL(link) } }
	external := func() { kit.Icon(k, "openInNew", 24, cs.OnSurfaceVariant, 0) }
	kit.GroupHeader(k, a.T("settingsAbout"), nil)
	kit.ListGroup(k,
		kit.ListItemSpec{
			ID: "about", Title: a.T("appTitle"), Subtitle: a.T("aboutVersion", "version", Version) + " · " + a.T("aboutLicense"),
			Leading: func(mui.Color) { kit.Avatar(k, kit.AvatarSpec{Name: "vfox+", Icon: "sdks", Size: 40}) },
		},
		kit.ListItemSpec{
			ID: "source", Title: a.T("aboutSource"), Subtitle: linkRepository, Leading: icon(k, "sourceCode"), Trailing: external,
			OnClick: open(linkRepository),
		},
		kit.ListItemSpec{
			ID: "docs", Title: a.T("aboutDocs"), Subtitle: linkVfoxDocs, Leading: icon(k, "docs"), Trailing: external,
			OnClick: open(linkVfoxDocs),
		},
		kit.ListItemSpec{
			ID: "licenses", Title: a.T("aboutLicenses"), Leading: icon(k, "license"),
			Trailing: func() { kit.Icon(k, "chevronRight", 24, cs.OnSurfaceVariant, 0) }, OnClick: a.showLicenses,
		},
	)
}
