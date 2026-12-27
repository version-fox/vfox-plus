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
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// seedColors are the accent colours to choose from.
var seedColors = []uint32{
	settings.DefaultSeedColor, 0xFFD9473B, 0xFFC2407A, 0xFF7E57C2, 0xFF3F6FD8, 0xFF0B8A9A, 0xFF3E8E41, 0xFF8D7B1E,
}

// seedColorNames are the messages that name the accent colours, in their order, which say what a swatch is without
// its colour being seen.
var seedColorNames = []string{
	"colorOrange", "colorRed", "colorPink", "colorPurple", "colorBlue", "colorTeal", "colorGreen", "colorOlive",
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
	keyGithubBaseURL     = "github.baseUrl"
)

var knownConfigKeys = map[string]bool{
	keyProxyEnable: true, keyProxyURL: true, keyRegistry: true, keyStorage: true, keyLegacyEnable: true,
	keyLegacyStrategy: true, keyCache: true, keyHTTPTimeout: true, keyDownloadTimeout: true, keyGitignore: true,
	keyDiagnosticsOnUse: true, keyDiagnosticsIgnore: true, keyPathMode: true, keyPathPreserve: true, keyAliases: true,
	keyGithubBaseURL: true,
}

// configKeys are the keys of the configuration that the settings page edits.
var configKeys = []string{
	keyProxyEnable, keyProxyURL, keyRegistry, keyStorage, keyLegacyEnable, keyLegacyStrategy, keyCache, keyHTTPTimeout,
	keyDownloadTimeout, keyGitignore, keyDiagnosticsOnUse, keyDiagnosticsIgnore, keyPathMode, keyPathPreserve, keyAliases,
	keyGithubBaseURL,
}

// settingsPage holds the preferences of the application and the configuration of
// vfox.
func (a *App) settingsPage(k kit.Ctx) {
	model := a.model()
	em := a.mirror.env(model)
	// The version and the vfox configuration below need vfox; probing starts
	// here when the user opens Settings, off the main thread.
	mui.Watch(func() state.VfoxAvailability { return em.vfox.Get().Availability }, func(availability, _ state.VfoxAvailability) {
		if availability == state.VfoxUnknown {
			go model.Vfox.EnsureChecked()
		}
	})
	// The configuration is read once vfox can be used, and again as what was read goes, as when the environment is made
	// again. A failed read is not tried again by itself: the page offers to.
	mui.Watch(func() bool {
		c := em.config.Get()
		return em.vfox.Get().Availability.Usable() && !c.Has && !c.Loading && c.Err == nil
	}, func(load, _ bool) {
		if load {
			model.VfoxConfig.Load()
		}
	})
	kit.Pane(k, func() {
		mui.ScrollView().Style(s.Grow(1)).Children(func() {
			kit.PageHeader(k, func() string { return a.T("navSettings") }, "", nil)
			kit.ContentWidth(k, 840, func() {
				// Each group comes in on its turn, the first eight one after another (kit.RisingSection).
				mui.Column().Style(s.Padding(0, gapXL, gapXXL, gapXL)).Children(func() {
					for i, section := range []func(){
						func() { a.appearanceSection(k) },
						func() { a.webSection(k) },
						func() { a.sshSection(k) },
						func() { a.vfoxSection(k, model) },
						func() { a.editorSection(k) },
						func() { a.backupSection(k) },
						func() { a.updateSection(k) },
						func() { a.configSection(k, model) },
						func() { a.aboutSection(k) },
					} {
						if groupsRise {
							kit.RisingSection(k, i, section)
						} else {
							kit.SectionColumn(section)
						}
					}
				})
			})
		})
	}).Style(s.Grow(1))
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
		a.mustSee(a.T("settingsNotSaved", "reason", a.describeError(err)))
	}
	return err == nil
}

func (a *App) appearanceSection(k kit.Ctx) {
	current := a.mirror.settings
	kit.GroupHeader(k, func() string { return a.T("settingsAppearance") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		wrap := a.wideSettingsWrap()
		themeNow := func() settings.ThemePreference { return current.Get().Theme }
		motionNow := func() settings.MotionPreference { return current.Get().Motion }
		systemColorNow := func() bool { return current.Get().UseSystemColor }
		seedNow := func() uint32 { return current.Get().SeedColor }
		languageNow := func() settings.LanguagePreference { return current.Get().Language }
		items := []kit.ListItemSpec{
			{
				ID: "theme", Title: a.T("settingsTheme"), Wrap: wrap,
				Leading: kit.PulsingIcon(k, "darkMode", themeNow), Parts: kit.PulsingParts(k, themeNow),
				Trailing: func() {
					kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
						return kit.ButtonGroupSpec{
							ID: "theme-group", Selected: string(current.Get().Theme),
							OnSelect: func(value string) {
								a.updateSettings(func(s *settings.AppSettings) { s.Theme = settings.ThemePreference(value) })
							},
							Segments: []kit.Segment{
								{Value: string(settings.ThemeSystem), Label: a.T("themeSystem"), Icon: "systemMode"},
								{Value: string(settings.ThemeLight), Label: a.T("themeLight"), Icon: "lightMode"},
								{Value: string(settings.ThemeDark), Label: a.T("themeDark"), Icon: "darkMode"},
							},
							MaxWidth: a.settingsContentWidth(), Collapse: true,
						}
					})
				},
			},
			{
				ID: "motion", Title: a.T("settingsMotion"), Wrap: wrap,
				Leading: kit.PulsingIcon(k, "motion", motionNow), Parts: kit.PulsingParts(k, motionNow),
				Trailing: func() {
					kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
						return kit.ButtonGroupSpec{
							ID: "motion-group", Selected: string(current.Get().Motion),
							OnSelect: func(value string) {
								a.updateSettings(func(s *settings.AppSettings) { s.Motion = settings.MotionPreference(value) })
							},
							Segments: []kit.Segment{
								{Value: string(settings.MotionSystem), Label: a.T("motionSystem")},
								{Value: string(settings.MotionFull), Label: a.T("motionFull")},
								{Value: string(settings.MotionReduced), Label: a.T("motionReduced")},
							},
							MaxWidth: a.settingsContentWidth(), Collapse: true,
						}
					})
				},
			},
			{
				ID: "system-color", Title: a.T("settingsSystemColor"),
				Leading: kit.PulsingIcon(k, "systemMode", systemColorNow), Parts: kit.PulsingParts(k, systemColorNow),
				Trailing: func() {
					kit.Switch(k, func() kit.SwitchSpec {
						return kit.SwitchSpec{
							ID: "system-color-switch", On: current.Get().UseSystemColor, Label: a.T("settingsSystemColor"),
							OnChange: func(on bool) { a.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = on }) },
						}
					})
				},
				OnClick: func() {
					a.updateSettings(func(s *settings.AppSettings) { s.UseSystemColor = !s.UseSystemColor })
				},
			},
			{
				ID: "color", Title: a.T("settingsColor"),
				Leading: kit.PulsingIcon(k, "palette", seedNow), Parts: kit.PulsingParts(k, seedNow),
				SubtitleWidget: func(func() kit.Color) {
					mui.Row().Style(s.Wrap(true), s.Gap(gapS), s.Margin(gapS, 0, 0, 0)).Children(func() {
						for i, seed := range seedColors {
							chosen := func() bool {
								now := current.Get()
								return !now.UseSystemColor && now.SeedColor == seed
							}
							// Each swatch pops in on its turn, pops again where it is chosen, and the one that is chosen has a ring.
							swatchSlot(k, i, seed, chosen, func() {
								kit.ColorSwatch(k, func() kit.SwatchSpec {
									return kit.SwatchSpec{
										ID: "swatch" + itoa(i), Seed: seed, Label: a.T(seedColorNames[i]), Selected: chosen(),
										OnClick: func() {
											a.updateSettings(func(s *settings.AppSettings) { s.SeedColor, s.UseSystemColor = seed, false })
										},
									}
								})
							})
						}
					})
				},
			},
			{
				ID: "language", Title: a.T("settingsLanguage"), Wrap: wrap,
				Leading: kit.PulsingIcon(k, "language", languageNow), Parts: kit.PulsingParts(k, languageNow),
				Trailing: func() {
					kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
						return kit.ButtonGroupSpec{
							ID: "language-group", Selected: string(current.Get().Language),
							OnSelect: func(value string) {
								a.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguagePreference(value) })
							},
							Segments: []kit.Segment{
								{Value: string(settings.LanguageSystem), Label: a.T("languageSystem")},
								// Language names are always shown in their own language.
								{Value: string(settings.LanguageEnglish), Label: "English"},
								{Value: string(settings.LanguageSimplifiedChinese), Label: "简体中文"},
							},
							MaxWidth: a.settingsContentWidth(), Collapse: true,
						}
					})
				},
			},
		}
		// The colours are there while the colour of the desktop is not the one in use: with it they have nothing to choose.
		if current.Get().UseSystemColor {
			items = slices.DeleteFunc(items, func(item kit.ListItemSpec) bool { return item.ID == "color" })
		}
		return items
	}, kit.CollapseRows())
}

// settingsPageWidth is the width in dp of the content of the settings, at most 840, and settingsItemWidth the width of an
// item in it: the content less the space around the items. A binding follows them.
func (a *App) settingsPageWidth() float32 { return min(a.pageWidth(), 840) }
func (a *App) settingsItemWidth() float32 { return a.settingsPageWidth() - 2*gapXL }

// settingsContentWidth is the width in dp that what is under the text of an item of the settings can have: the item less
// its padding and the icon that it starts with. A binding follows it.
func (a *App) settingsContentWidth() float32 {
	return a.settingsItemWidth() - 2*gapL - 40
}

// environmentWidth is the width in dp of the field of the environment variables and of what is above and under it: the
// example in it, of 53 characters, is in one line.
const environmentWidth = 480

// wideSettingsWrap tells whether the buttons at the end of the items of the
// settings move under their text: the items are as wide as the content of the
// page less the space around them, and the content is 840 dp at most. A binding follows it.
func (a *App) wideSettingsWrap() bool {
	return a.settingsItemWidth() < a.wrapItemWidth()
}

// followEnvironment keeps the field of the environment variables of model with those that are stored,
// which are saved as a whole: the options of a plugin, another device and a dialog change them
// too, and a field that kept what it was filled with would take what they set away again on Save.
// What the person typed and has not saved stays, and what changed elsewhere is added to it.
func (a *App) followEnvironment(model *state.EnvModel) {
	mui.WatchFunc(func() map[string]string {
		return a.mirror.settings.Get().Environment(model.ID()).ExtraEnvironment
	}, func(stored, _ map[string]string) {
		p := &a.pages
		switch {
		case !p.environmentReady:
			p.environmentReady = true
			p.environmentText.Set(settings.FormatEnvironmentLines(stored))
		case maps.Equal(stored, p.environmentStored):
			return
		default:
			p.environmentText.Set(mergeEnvironment(p.environmentText.Peek(), p.environmentStored, stored))
		}
		p.environmentStored = maps.Clone(stored)
	}, maps.Equal)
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

func (a *App) vfoxSection(k kit.Ctx, model *state.EnvModel) {
	em := a.mirror.env(model)
	a.followEnvironment(model)
	kit.GroupHeader(k, func() string {
		if model.Local() {
			return a.T("settingsVfox")
		}
		return a.T("environmentSettingsHeader", "name", a.environmentName(a.environmentInfo(model.ID(), em.vfox.Get())))
	}, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		v := em.vfox.Get()
		executable := v.Executable
		if !v.HasExecutable {
			executable = "vfox"
		}
		source := a.T("settingsExecutableMissing")
		if v.HasExecutable {
			source = a.T("settingsExecutableDetected")
			if v.Custom {
				source = a.T("settingsExecutableCustom")
			}
		}
		parts := []string{executable, source}
		if v.HasVersion {
			parts = append(parts, a.T("settingsVfoxVersion", "version", v.Version))
		}
		executableNow := func() string { return em.vfox.Get().Executable }
		extraNow := func() string {
			return settings.FormatEnvironmentLines(a.mirror.settings.Get().Environment(model.ID()).ExtraEnvironment)
		}
		return []kit.ListItemSpec{
			{
				ID: "executable", Title: a.T("settingsExecutable"), Subtitle: strings.Join(parts, " · "), Wrap: a.wideSettingsWrap(),
				Leading: kit.PulsingIcon(k, "terminal", executableNow), Parts: kit.PulsingParts(k, executableNow),
				Trailing: func() {
					mui.Row().Style(s.Gap(gapXS)).Children(func() {
						type mark int
						mui.DynamicOn(func() mark {
							v := em.vfox.Get()
							switch {
							case v.Checking:
								return 1
							case v.Custom:
								return 2
							}
							return 0
						}, func(now mark) {
							switch now {
							case 1:
								kit.LoadingIndicator(k, func() kit.LoadingSpec {
									return kit.LoadingSpec{ID: "checking", Size: 36, Label: a.T("environmentChecking")}
								})
							case 2:
								kit.IconButton(k, func() kit.IconButtonSpec {
									return kit.IconButtonSpec{
										ID: "detect", Icon: "refresh", Tooltip: a.T("settingsExecutableDetect"),
										OnClick: func() { a.setExecutable(model, "") },
									}
								})
							}
						})
						if model.Local() {
							kit.Button(k, func() kit.ButtonSpec {
								return kit.ButtonSpec{ID: "browse", Kind: kit.TonalButton, Label: a.T("actionBrowse"), OnClick: a.locateVfox}
							})
							return
						}
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "change-executable", Kind: kit.TonalButton, Label: a.T("environmentExecutableChange"),
								OnClick: func() { a.askExecutable(model) },
							}
						})
					})
				},
			},
			{
				ID: "environment", Title: a.T("settingsEnvironment"),
				Leading: kit.PulsingIcon(k, "environment", extraNow), Parts: kit.PulsingParts(k, extraNow),
				SubtitleWidget: func(func() kit.Color) {
					// The field has a width of its own: it was as wide as the line of help above it, and got narrower when the
					// line did.
					mui.Column().Style(s.Width(func() float32 { return min(scaled(k, environmentWidth), a.settingsContentWidth()) }),
						s.Margin(gapS, 0, 0, 0)).Children(func() {
						kit.TextField(k, func() kit.TextFieldSpec {
							return kit.TextFieldSpec{
								ID: "environment", Text: a.pages.environmentText, Lines: 3, MaxLines: 8, Monospace: true,
								Hint: "VFOX_NODEJS_MIRROR=https://npmmirror.com/mirrors/node", Error: a.pages.environmentError.Get(),
							}
						}).Style(s.Margin(gapM, 0, 0, 0))
						kit.Button(k, func() kit.ButtonSpec {
							return kit.ButtonSpec{
								ID: "save-environment", Kind: kit.FilledButton, Label: a.T("actionSave"),
								OnClick: func() { a.saveEnvironment(a.pages.environmentText.Peek()) },
							}
						}).Style(s.AlignSelf(s.End), s.Margin(gapS, 0, 0, 0))
					})
				},
			},
		}
	})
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
	update := a.pages.update
	kit.GroupHeader(k, func() string { return a.T("updateTitle") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		wrap := a.wideSettingsWrap()
		status := kit.ListItemSpec{
			ID: "update-status", Title: a.T("updateCurrent", "version", Version), Subtitle: a.updateStatus(),
			Leading: icon(k, "update"), Wrap: wrap, Trailing: func() { a.updateAction(k) },
		}
		if update.Get().downloading {
			// How far the download has come, across the row.
			status.Below = func() {
				kit.WavyProgress(k, func() kit.WavySpec {
					u := update.Get()
					return kit.WavySpec{ID: "update-progress", Value: max(u.progress, 0), Indeterminate: u.progress < 0, Label: a.updateStatus()}
				}).Style(s.Margin(0, 0, 0, 40))
			}
		}
		items := []kit.ListItemSpec{status}
		if path := update.Get().path; path != "" {
			items = append(items, kit.ListItemSpec{
				ID: "update-path", Title: a.T("updateDownloaded", "path", path),
				Leading: icon(k, "folder"), Wrap: wrap,
				Trailing: func() {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "copy-path", Kind: kit.TextButton, Label: a.T("actionCopy"),
							OnClick: func() { a.copy(update.Peek().path); a.notify(a.T("actionCopied")) },
						}
					})
				},
			})
		}
		mirrorNow := func() string { return a.mirror.settings.Get().UpdateMirror }
		return append(items, kit.ListItemSpec{
			ID: "update-mirror", Title: a.T("updateMirror"),
			Leading: kit.PulsingIcon(k, "mirror", mirrorNow), Parts: kit.PulsingParts(k, mirrorNow), Wrap: wrap,
			Trailing: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					spec := kit.TextFieldSpec{
						ID: "update-mirror-field", Hint: "https://gh-proxy.org/", Text: a.pages.updateMirrorText,
						Monospace: true, OnSubmit: a.keepUpdateMirror, OnBlur: a.keepUpdateMirror,
						OnChange: func(string) { a.pages.updateMirrorRefused.Set(false) },
					}
					if a.pages.updateMirrorRefused.Get() {
						spec.Error = a.T("variableInvalidAddress")
					}
					return spec
				}).Style(s.Width(func() float32 { return min(scaled(k, 300), a.settingsContentWidth()) }))
			},
		})
	})
}

// followUpdateMirror keeps the field of the mirror with the one of the settings, also when it
// changed elsewhere, as the field of the port is.
func (a *App) followUpdateMirror() {
	mui.Watch(func() string { return a.mirror.settings.Get().UpdateMirror }, func(stored, _ string) {
		p := &a.pages
		if !p.updateMirrorReady || stored != p.updateMirrorSeen {
			p.updateMirrorReady, p.updateMirrorSeen = true, stored
			p.updateMirrorText.Set(stored)
			// A mirror that was saved before this was checked, or written into the file, says so too.
			p.updateMirrorRefused.Set(!update.ValidMirror(stored))
		}
	})
}

// keepUpdateMirror saves the mirror when its field is submitted or left, where the person
// changed it, or where the settings could not be saved, which is then tried again. What is
// no address of a mirror is not saved: the field keeps it, and says what an address is.
func (a *App) keepUpdateMirror(text string) {
	value := strings.TrimSpace(text)
	if !update.ValidMirror(value) {
		a.pages.updateMirrorRefused.Set(true)
		return
	}
	if value != a.workspace.Settings.Settings().UpdateMirror || a.workspace.Settings.SaveError() != nil {
		a.saveUpdateMirror(value)
	}
}

// updateStatus is the subtitle of the update row, which a binding follows.
func (a *App) updateStatus() string {
	u := a.pages.update.Get()
	switch {
	case u.checking:
		return a.T("updateChecking")
	case u.downloading:
		if u.progress >= 0 {
			return a.T("updateDownloading") + " " + itoa(int(math.Floor(u.progress*100))) + "%"
		}
		return a.T("updateDownloading")
	case u.err != "":
		return u.err
	case u.hasRelease && u.release.NewerThan(Version):
		return a.T("updateAvailable", "version", u.release.Version())
	case u.checked:
		return a.T("updateUpToDate")
	}
	return ""
}

// updateStage is what the update row offers: to check, to download, the releases, or how far it has come.
type updateStage int

const (
	updateIdle updateStage = iota
	updateBusyChecking
	updateBusyDownloading
	updateFailed
	updateNewer
	updateCurrent
)

// updateAction is the trailing action of the update row: check, download, open releases, or progress.
func (a *App) updateAction(k kit.Ctx) {
	update := a.pages.update
	mui.DynamicOn(func() updateStage {
		u := update.Get()
		switch {
		case u.checking:
			return updateBusyChecking
		case u.downloading:
			return updateBusyDownloading
		case u.err != "":
			return updateFailed
		case u.hasRelease && u.release.NewerThan(Version):
			return updateNewer
		case u.checked:
			return updateCurrent
		}
		return updateIdle
	}, func(stage updateStage) {
		check := func(kind kit.ButtonKind) {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "update-check", Kind: kind, Label: a.T("updateCheck"), OnClick: func() { a.checkUpdate(false) }}
			})
		}
		switch stage {
		case updateBusyChecking:
			kit.LoadingIndicator(k, func() kit.LoadingSpec {
				return kit.LoadingSpec{ID: "update-checking", Size: 36, Label: a.T("updateChecking")}
			})
		case updateBusyDownloading:
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "update-cancel", Kind: kit.TextButton, Label: a.T("actionCancel"), OnClick: a.cancelUpdate}
			})
		case updateNewer:
			release := mui.Untrack(update.Get).release
			mui.Row().Style(s.Gap(gapXS), s.Wrap(true)).Children(func() {
				if lines, _ := release.Notes(); len(lines) > 0 {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "update-notes", Kind: kit.TextButton, Label: a.T("updateNotes"), OnClick: func() { a.showReleaseNotes(release) },
						}
					})
				}
				if _, ok := platformAsset(release); ok {
					kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID: "update-download", Kind: kit.FilledButton, Label: a.T("updateDownload"),
							OnClick: func() { a.downloadUpdate() },
						}
					})
				}
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID: "update-releases", Kind: kit.TextButton, Label: a.T("updateOpenReleases"),
						OnClick: func() { a.openURL(release.Page) },
					}
				})
			})
		case updateCurrent:
			check(kit.TextButton)
		default:
			check(kit.TonalButton)
		}
	})
}

// saveEnvironment stores the environment variables that vfox runs with.
func (a *App) saveEnvironment(text string) {
	parsed := settings.ParseEnvironmentLines(text)
	if len(parsed.InvalidLines) > 0 {
		lines := make([]string, len(parsed.InvalidLines))
		for i, line := range parsed.InvalidLines {
			lines[i] = itoa(line)
		}
		a.pages.environmentError.Set(a.T("settingsEnvironmentInvalid", "count", len(lines), "lines", strings.Join(lines, a.T("listSeparator"))))
		return
	}
	a.pages.environmentError.Set("")
	a.model().UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.ExtraEnvironment = parsed.Variables
		return current
	})
	if a.settingsSaved() {
		a.notify(a.T("settingsSaved"))
	}
}

// strategyChoices are what vfox does with the version files of other tools.
func (a *App) strategyChoices() []kit.Choice {
	return []kit.Choice{
		{Value: "specified", Label: a.T("strategySpecified")},
		{Value: "latest_installed", Label: a.T("strategyLatestInstalled")},
		{Value: "latest_available", Label: a.T("strategyLatestAvailable")},
	}
}

// configSection edits the configuration of vfox, key by key.
func (a *App) configSection(k kit.Ctx, model *state.EnvModel) {
	em := a.mirror.env(model)
	kit.GroupHeader(k, func() string { return a.T("settingsVfoxConfig") }, nil)
	type shape int
	const (
		unusable shape = iota
		loading
		loaded
	)
	mui.DynamicOn(func() shape {
		switch {
		case !em.vfox.Get().Availability.Usable():
			return unusable
		case !em.config.Get().Has:
			return loading
		}
		return loaded
	}, func(now shape) {
		switch now {
		case loading:
			mui.Column().Style(s.Height(240)).Children(func() {
				a.loadingOrError(k, func() string { return a.T("settingsVfoxConfigError") }, func() error { return em.config.Get().Err },
					func() { model.VfoxConfig.Load() })
			})
		case loaded:
			a.followStorage(model)
			// Where vfox downloads and installs. The address of the proxy shows while downloads go through it.
			proxied := mui.NewMemo(func() bool { return a.chosenValue(em.config, keyProxyEnable) == "true" })
			kit.ListGroup(k, func() []kit.ListItemSpec {
				items := []kit.ListItemSpec{a.configSwitch(k, model, keyProxyEnable, "proxy", a.says("configProxyEnable"))}
				if proxied.Get() {
					items = append(items, a.configText(k, model, keyProxyURL, a.says("configProxyUrl"), "", literal("http://127.0.0.1:7890")))
				}
				return append(items,
					a.configText(k, model, keyRegistry, a.says("configRegistry"), "registry", a.says("configRegistryHint")),
					a.githubItem(k, model),
					a.storageItem(k, model),
				)
			}).Style(s.Margin(0, 0, gapL, 0))
			kit.ListGroup(k, func() []kit.ListItemSpec {
				return []kit.ListItemSpec{
					a.configSwitch(k, model, keyLegacyEnable, "legacyFiles", a.says("configLegacyEnable")),
					a.configChoice(k, model, keyLegacyStrategy, "versionFile", a.T("configLegacyStrategy"), a.strategyChoices),
					a.configSwitch(k, model, keyGitignore, "gitignore", a.says("configGitignore")),
					a.configChoice(k, model, keyPathMode, "environment", a.T("configPathMode"), func() []kit.Choice {
						return []kit.Choice{
							{Value: "legacy", Label: a.T("pathModeLegacy")},
							{Value: "baseline", Label: a.T("pathModeBaseline")},
							{Value: "aggressive", Label: a.T("pathModeAggressive")},
						}
					}),
				}
			})
			a.advancedConfig(k, model)
		}
	})
}

// advancedConfig folds away the settings of vfox that are rarely changed, with those that the page has no control of its
// own for.
func (a *App) advancedConfig(k kit.Ctx, model *state.EnvModel) {
	em := a.mirror.env(model)
	open := a.pages.advancedOpen
	cs := k.Colors()
	turn := k.Animate(func() float32 { return 180 * kit.Flag(open.Get()) }, kit.FastSpatial)
	// The title is a row that opens the rest, with a chevron that turns and the room growing on the spring.
	kit.Discloses(kit.ListItem(k, func() kit.ListItemSpec {
		position := kit.PosSingle
		if open.Get() {
			position = kit.PosFirst
		}
		return kit.ListItemSpec{
			ID: "advanced-config", Title: a.T("settingsAdvanced"), Leading: icon(k, "advanced"), Position: position,
			OnClick: func() { open.Set(!open.Peek()) },
			Trailing: func() {
				kit.Icon(k, "expandMore", 24, cs.OnSurfaceVariant, 0).Style(mui.LivePose(mui.AnimatedPose{Rotate: turn}))
			},
		}
	}), open.Get, nil).Style(s.Margin(gapM, 0, 0, 0))
	kit.Collapsible(k, "advanced", open, func() {
		mui.Column().Style(s.Margin(gapS, 0, 0, 0)).Children(func() {
			a.advancedList(k, model, em)
		})
	})
}

// advancedList is what the row of the advanced settings opens.
func (a *App) advancedList(k kit.Ctx, model *state.EnvModel, em *envMirror) {
	kit.ListGroup(k, func() []kit.ListItemSpec {
		var items []kit.ListItemSpec
		// What is kept in the PATH has a meaning with the modes that rebuild it: with the other it is not there.
		if a.chosenValue(em.config, keyPathMode) != "legacy" && a.chosenValue(em.config, keyPathMode) != "" {
			items = append(items, a.configText(k, model, keyPathPreserve, a.says("configPathPreserve"), "folder", literal(`["/opt/corp/bin"]`)))
		}
		return append(items,
			a.configSwitch(k, model, keyDiagnosticsOnUse, "diagnostics", a.says("configDiagnosticsOnUse")),
			a.configText(k, model, keyDiagnosticsIgnore, a.says("configDiagnosticsIgnore"), "ignoreFinding", literal(`["sdk.drift:flutter@3.47.0"]`)),
		)
	}, kit.CollapseRows()).Style(s.Margin(0, 0, gapL, 0))
	kit.ListGroup(k, func() []kit.ListItemSpec {
		return []kit.ListItemSpec{
			a.configText(k, model, keyCache, a.says("configCache"), "cache", literal("12h")),
			a.configText(k, model, keyHTTPTimeout, a.says("configHttpTimeout"), "timeout", literal("30s")),
			a.configText(k, model, keyDownloadTimeout, a.says("configDownloadTimeout"), "install", literal("30m")),
		}
	})
	other := func() []kit.ListItemSpec {
		var other []kit.ListItemSpec
		for _, entry := range em.config.Get().Value {
			if !knownConfigKeys[entry.Key] {
				other = append(other, a.configText(k, model, entry.Key, literal(entry.Key), "vfoxConfig", literal("")))
			}
		}
		return other
	}
	mui.Show(func() bool { return len(other()) > 0 }, func() {
		kit.GroupHeader(k, func() string { return a.T("configOther") }, nil)
		kit.ListGroup(k, other)
	})
}

// resetConfig takes the value of key back to its default in the background, and says so with the button that sets
// previous, the value that it had, again; failed runs where vfox kept it.
func (a *App) resetConfig(model *state.EnvModel, key, previous string, failed func()) {
	config := model.VfoxConfig
	go func() {
		err := config.Reset(key)
		a.post(func() {
			if err != nil {
				a.notifyOf(model, a.describeError(err))
				if failed != nil {
					failed()
				}
				return
			}
			if previous == "" {
				a.notify(a.T("settingsSaved"))
				return
			}
			a.env.ShowSnackbar(kit.Snack{
				Text: a.T("configWasReset", "key", key), Action: a.T("actionUndo"), Group: "config:" + model.ID() + ":" + key,
				Where: a.elsewhere(model),
				// A value that is being saved is not read yet, and counts as a change.
				OnAction: a.unlessChanged(configValue(model, key), func() bool { return config.IsSaving(key) },
					func(reason string) { a.notUndone(model, key, reason) },
					func() { a.restoreConfig(model, key, previous) }),
			})
		})
	}()
}

// restoreConfig sets previous, which the key had before its reset, again in the environment of model, in the background, and says
// of the key why vfox did not take it.
func (a *App) restoreConfig(model *state.EnvModel, key, previous string) {
	go func() {
		err := model.VfoxConfig.Set(key, previous)
		a.post(func() {
			if err != nil {
				a.notUndone(model, key, a.describeError(err))
				return
			}
			a.notifyOf(model, a.T("settingsSaved"))
		})
	}()
}

// saveConfig stores a vfox configuration value of the environment of model in the background, says whether that worked,
// and calls failed, if there is one, when it did not.
func (a *App) saveConfig(model *state.EnvModel, save func() error, failed func()) {
	go func() {
		err := save()
		a.post(func() {
			if err != nil {
				a.notifyOf(model, a.describeError(err))
				if failed != nil {
					failed()
				}
				return
			}
			a.notify(a.T("settingsSaved"))
		})
	}()
}

// chooseConfig saves the value of a switch or a list of the configuration of the environment of model, which shows it at once:
// vfox takes a moment, and where it keeps what it had, the control goes back to it, with why.
func (a *App) chooseConfig(store *mui.Store[configView], model *state.EnvModel, key, value string) {
	config := model.VfoxConfig
	at := chosenKey(store, key)
	a.pages.chosen.Update(func(chosen *map[string]string) { (*chosen)[at] = value })
	forget := func() {
		a.pages.chosen.Update(func(chosen *map[string]string) {
			if (*chosen)[at] == value {
				delete(*chosen, at)
			}
		})
	}
	go func() {
		err := config.Set(key, value)
		a.post(func() {
			forget()
			if err != nil {
				a.notifyOf(model, a.describeError(err))
			}
		})
	}()
}

// chosenKey is the key of a choice in a.pages.chosen: the key of the configuration of one environment, since
// the same key in another environment is another value. The store is the environment's own.
func chosenKey(store *mui.Store[configView], key string) string {
	return fmt.Sprintf("%p\x00%s", store, key)
}

// chosenValue is what the switch or the list of key shows: what was just chosen, while vfox saves it, or what the
// configuration holds. A binding follows it.
func (a *App) chosenValue(store *mui.Store[configView], key string) string {
	if value, ok := a.pages.chosen.Get()[chosenKey(store, key)]; ok {
		return value
	}
	return store.Get().valueFor(key)
}

// literal is the function of a text that is the same in every language, where the words of a message are expected.
func literal(text string) func() string { return func() string { return text } }

// configSwitch is a switch for a value of the vfox configuration that is true or false. A binding makes it, and title is
// what names it, which the switch, made once, follows.
func (a *App) configSwitch(k kit.Ctx, model *state.EnvModel, key, iconName string, title func() string) kit.ListItemSpec {
	store := a.mirror.env(model).config
	on := func() bool { return a.chosenValue(store, key) == "true" }
	saving := func() bool { return store.Get().Saving[key] }
	// The switch takes the new place at once; a press that comes while it is saved does nothing.
	toggle := func() {
		if saving() {
			return
		}
		a.chooseConfig(store, model, key, boolText(!mui.Untrack(on)))
	}
	return kit.ListItemSpec{
		ID: key, Title: title(), Leading: configLeadingFor(k, iconName, on), Parts: configPartsFor(k, iconName, on),
		OnClick: toggle, Unavailable: a.readOnly(model),
		Trailing: func() {
			kit.Switch(k, func() kit.SwitchSpec {
				return kit.SwitchSpec{
					ID: key + ".switch", On: on(), Label: title(), Disabled: a.readOnly(model), OnChange: func(bool) { toggle() },
				}
			})
		},
	}
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// configChoice is a dropdown for a value of the vfox configuration that is one of choices. A binding makes it.
func (a *App) configChoice(k kit.Ctx, model *state.EnvModel, key, iconName, title string, choices func() []kit.Choice) kit.ListItemSpec {
	return a.configChoiceUnless(k, model, key, iconName, title, choices, nil)
}

// configOn tells whether a switch of the vfox configuration is on, which a binding follows.
func (a *App) configOn(model *state.EnvModel, key string) bool {
	return a.chosenValue(a.mirror.env(model).config, key) == "true"
}

// configChoiceUnless is configChoice, disabled while off says so: a choice that has no meaning for now is not offered.
func (a *App) configChoiceUnless(k kit.Ctx, model *state.EnvModel, key, iconName, title string, choices func() []kit.Choice, off func() bool) kit.ListItemSpec {
	store := a.mirror.env(model).config
	chosen := func() string { return a.chosenValue(store, key) }
	return kit.ListItemSpec{
		ID: key, Title: title, Wrap: a.wideSettingsWrap(),
		Leading: configLeadingFor(k, iconName, chosen), Parts: configPartsFor(k, iconName, chosen), Unavailable: off != nil && off(),
		Trailing: func() {
			kit.Dropdown(k, func() kit.DropdownSpec {
				return kit.DropdownSpec{
					ID: key + ".dropdown", Value: a.chosenValue(store, key), Choices: choices(), Disabled: a.readOnly(model) || off != nil && off(),
					OnSelect: func(selection string) {
						if !store.Peek().Saving[key] {
							a.chooseConfig(store, model, key, selection)
						}
					},
				}
			})
		},
	}
}

// configField is what a setting of the configuration remembers. A text field: the value of the key that the field shows,
// the one that was saved last, and the text, which the field makes. A list, which is only reset: whether its button was
// pressed and still has the keyboard.
type configField struct {
	stored, saved string
	known         bool
	text          *mui.Signal[string]
	resetting     *mui.Signal[bool]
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
// user presses Enter or leaves the field; an empty field resets the key. A binding makes it; title names it and hint is
// what the field says while it is empty, which the field and its buttons, made once, follow.
func (a *App) configText(
	k kit.Ctx, model *state.EnvModel, key string, title func() string, iconName string, hint func() string,
) kit.ListItemSpec {
	config := model.VfoxConfig
	store := a.mirror.env(model).config
	if store.Get().Lists[key] {
		return a.configList(k, model, key, title(), iconName)
	}
	memory := a.configFor(key)
	stored := func() string { return store.Get().valueFor(key) }
	save := func(text string) {
		value := strings.TrimSpace(text)
		// Submitting and then leaving the field must not save twice.
		if value == memory.saved {
			return
		}
		previous := memory.stored
		memory.saved = value
		failed := func() {
			// vfox kept what it had, which the field says again, unless the person has typed on,
			// and the value that it refused can be submitted again.
			if memory.saved == value {
				memory.saved = memory.stored
			}
			if strings.TrimSpace(memory.text.Peek()) == value {
				memory.text.Set(memory.stored)
			}
		}
		if value == "" {
			a.resetConfig(model, key, previous, failed)
			return
		}
		a.saveConfig(model, func() error { return config.Set(key, value) }, failed)
	}
	// The field waits for vfox while it saves, and takes no typing, though it keeps the focus it has (kit.TextField). What
	// the person typed before stays in the field for them, and is not saved over the value that vfox is asked about, also
	// where they leave the field meanwhile.
	leave := func(text string) {
		if !store.Peek().Saving[key] {
			save(text)
		}
	}
	// The input of the field, which the button that resets the value hands the keyboard to, as it goes with the value.
	var input mui.Element
	return kit.ListItemSpec{
		ID: key, Title: title(), Wrap: a.wideSettingsWrap(),
		Leading: configLeadingFor(k, iconName, stored), Parts: configPartsFor(k, iconName, stored),
		Trailing: func() {
			if memory.text == nil {
				memory.text = mui.NewSignal(mui.Untrack(stored))
			}
			// The field shows the value of the configuration, also when it changes elsewhere.
			mui.Watch(stored, func(value, _ string) {
				if !memory.known || value != memory.stored {
					memory.stored, memory.saved, memory.known = value, value, true
					memory.text.Set(value)
				}
			})
			kit.TextField(k, func() kit.TextFieldSpec {
				return kit.TextFieldSpec{
					ID: key + ".field", Hint: hint(), Text: memory.text, Dense: true, Disabled: store.Get().Saving[key] || a.readOnly(model),
					OnSubmit: save, OnBlur: leave, Ready: func(el mui.Element) { input = el },
					Trailing: func() {
						mui.Show(func() bool { return stored() != "" && !a.readOnly(model) }, func() {
							var reset mui.Element
							reset = kit.IconButton(k, func() kit.IconButtonSpec {
								// Every field with a value has the button: the name says which field it resets.
								tooltip := a.T("actionReset")
								return kit.IconButtonSpec{ID: key + ".reset", Icon: "close", Tooltip: tooltip, Name: tooltip + " " + title(), Size: 32, OnClick: func() {
									if reset.Focused() {
										input.Focus()
									}
									memory.text.Set("")
									save("")
								}}
							})
						})
					},
				}
			}).Style(s.Width(func() float32 { return min(scaled(k, 300), a.settingsContentWidth()) }))
		},
	}
}

// configList is a value of the vfox configuration that holds a list, which `vfox
// config` cannot set: it is shown as it is, and can be reset. A binding makes it.
func (a *App) configList(k kit.Ctx, model *state.EnvModel, key, title, iconName string) kit.ListItemSpec {
	config := model.VfoxConfig
	store := a.mirror.env(model).config
	value := store.Get().valueFor(key)
	valueNow := func() string { return store.Get().valueFor(key) }
	subtitle := a.T("configListReadOnly")
	if value != "" && value != "[]" {
		subtitle = value + "\n" + subtitle
	}
	item := kit.ListItemSpec{
		ID: key, Title: title, Subtitle: subtitle, SubtitleLines: 4, Wrap: a.wideSettingsWrap(),
		Leading: configLeadingFor(k, iconName, valueNow), Parts: configPartsFor(k, iconName, valueNow),
	}
	memory := a.configFor(key)
	if memory.resetting == nil {
		memory.resetting = mui.NewSignal(false)
	}
	empty := func() bool {
		value := store.Get().valueFor(key)
		return value == "" || value == "[]"
	}
	// The button is there while the list has something to reset, and once pressed until the focus leaves it, so that the
	// keyboard is not left nowhere as the list empties.
	if !empty() || memory.resetting.Get() {
		item.Trailing = func() {
			button := kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{
					ID: key + ".reset", Kind: kit.TextButton, Label: a.T("actionReset"),
					Disabled: empty() || store.Get().Saving[key] || a.readOnly(model),
					OnClick: func() {
						a.confirm("reset-list", confirmation{
							Title: a.says("configResetListTitle", "key", key), Icon: "advanced",
							Body:         a.says("configResetListBody", "value", store.Peek().valueFor(key)),
							ConfirmLabel: a.says("actionReset"), Destructive: true,
							OnConfirm: func() {
								memory.resetting.Set(true)
								a.saveConfig(model, func() error { return config.Reset(key) }, nil)
							},
						})
					},
				}
			})
			button.OnFocus(func(on bool) {
				if !on {
					memory.resetting.Set(false)
				}
			})
		}
	}
	return item
}

func (a *App) aboutSection(k kit.Ctx) {
	kit.GroupHeader(k, func() string { return a.T("settingsAbout") }, nil)
	// One row: the name with its version beside it, and the places that say more as icons at its end.
	kit.ListGroup(k, func() []kit.ListItemSpec {
		return []kit.ListItemSpec{{
			ID: "about", Title: a.T("appTitle"), Name: a.T("appTitle") + ", " + a.T("aboutVersion", "version", Version), Wrap: a.wideSettingsWrap(),
			Leading: func(func() kit.Color) { kit.Avatar(k, kit.AvatarSpec{Name: "vfox+", Icon: "sdks", Size: 40}) },
			TitleWidget: func(foreground func() kit.Color) {
				titleWithTags(k, func() string { return a.T("appTitle") }, kit.Type(kit.BodyLarge), foreground, func() []kit.TagSpec {
					return []kit.TagSpec{{Label: Version}}
				})
			},
			Trailing: func() {
				mui.Row().Style(s.Gap(gapXS), s.Wrap(true)).Children(func() {
					// Each link lifts while the pointer is over it or the keyboard has it (liftedLink).
					for _, link := range []struct{ id, icon, name, url string }{
						{"source", "sourceCode", "aboutSource", linkRepository},
						{"docs", "docs", "aboutDocs", linkVfoxDocs},
					} {
						liftedLink(k, func() mui.Element {
							return kit.IconButton(k, func() kit.IconButtonSpec {
								return kit.IconButtonSpec{ID: link.id, Icon: link.icon, Tooltip: a.T(link.name), OnClick: func() { a.openURL(link.url) }}
							})
						})
					}
					liftedLink(k, func() mui.Element {
						return kit.IconButton(k, func() kit.IconButtonSpec {
							return kit.IconButtonSpec{ID: "licenses", Icon: "license", Tooltip: a.T("aboutLicenses"), OnClick: a.showLicenses}
						})
					})
				})
			},
		}}
	})
}

// editorSection is the command that opens a project in the editor of the person, on this computer.
func (a *App) editorSection(k kit.Ctx) {
	mui.Watch(func() string { return a.mirror.settings.Get().Editor }, func(stored, _ string) {
		p := &a.pages
		if !p.editorReady || stored != p.editorSeen {
			p.editorReady, p.editorSeen = true, stored
			p.editorText.Set(stored)
		}
	})
	keep := func(text string) {
		value := strings.TrimSpace(text)
		if _, err := editorLaunch(value, "."); err != nil && value != "" {
			a.pages.editorText.Set(value)
			a.mustSee(a.T("editorFailed", "reason", err.Error()))
			return
		}
		if value != a.workspace.Settings.Settings().Editor || a.workspace.Settings.SaveError() != nil {
			a.pages.editorText.Set(value)
			a.updateSettings(func(s *settings.AppSettings) { s.Editor = value })
		}
	}
	kit.GroupHeader(k, func() string { return a.T("settingsEditorTitle") }, nil)
	kit.ListGroup(k, func() []kit.ListItemSpec {
		editorNow := func() string { return a.mirror.settings.Get().Editor }
		return []kit.ListItemSpec{{
			ID: "editor", Title: a.T("settingsEditor"), Subtitle: a.T("settingsEditorHelp"), Wrap: a.wideSettingsWrap(),
			Leading: kit.PulsingIcon(k, "editor", editorNow), Parts: kit.PulsingParts(k, editorNow),
			Trailing: func() {
				kit.TextField(k, func() kit.TextFieldSpec {
					return kit.TextFieldSpec{
						ID: "editor-field", Hint: "code", Text: a.pages.editorText, Monospace: true, OnSubmit: keep, OnBlur: keep,
					}
				}).Style(s.Width(func() float32 { return min(scaled(k, 300), a.settingsContentWidth()) }))
			},
		}}
	})
}
