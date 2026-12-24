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

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// settingsAppSection holds the settings of the application that the computer keeps:
// vfox's executable, the language of the application and the extra environment, and
// the language of this phone's screens, which the phone keeps itself. The executable
// and the variables choose the program that the tasks start and what it runs with:
// the computer alone changes them, and refuses another device (changeOnComputer), so
// the phone shows them and says where they are changed.
func (r *Root) settingsAppSection(k kit.Ctx) {
	screenLanguage := r.screenLanguage
	res := r.src.settings.use(k, one{})
	saved := func() (remote.AppSettings, bool) { return res.Get().Value() }
	loaded := func() bool { _, loaded := saved(); return loaded }
	language := func() string {
		if value, loaded := saved(); loaded && value.Language != "" {
			return value.Language
		}
		return remote.LanguageSystem
	}
	picked := ui.NewSignal(asked[string]{})
	followComputer(picked, func() (string, uint64, bool) { return language(), res.Get().Answer(), loaded() })
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.GroupHeader(k, msg("phoneApp"), nil)
		settingsOnComputer(k, "terminal", msg("phoneVfoxExecutable"), func() settingsShown {
			value, _ := saved()
			if value.VfoxExecutable == "" {
				return settingsShown{Text: tr("settingsExecutableDetected")}
			}
			return settingsShown{Text: value.VfoxExecutable, Mono: true}
		}, loaded)
		settingsCard(k, func() {
			settingsHeaderSaying(k, "language", msg("phoneApplicationLanguage"), nil, func() settingsSaid {
				return settingsSaid{text: chosenValue(picked, language()), said: loaded()}
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				settingsChoice(k, func() kit.ButtonGroupSpec {
					group := kit.ButtonGroupSpec{
						ID: "language-group", Selected: chosenValue(picked, language()),
						Segments: []kit.Segment{
							{Value: remote.LanguageSystem, Label: tr("languageSystem")},
							{Value: remote.LanguageEnglish, Label: englishName},
							{Value: remote.LanguageSimplifiedChinese, Label: chineseName},
						},
					}
					// The choice is what the computer keeps, which shows at once and goes back where the computer refuses it.
					if loaded() {
						group.OnSelect = func(value string) {
							asking(picked, language(), value)
							r.settingsPutLanguage(value, func(took uint64, err error) { answered(picked, took, err) })
						}
					}
					return group
				})
			})
		})
		settingsCard(k, func() {
			settingsHeaderSaying(k, "globalScope", msg("phoneSetUILanguage"), msg("phoneSetUILanguageHelp"), func() settingsSaid {
				return settingsSaid{text: string(screenLanguage.Get()), said: true}
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				settingsChoice(k, func() kit.ButtonGroupSpec {
					return kit.ButtonGroupSpec{
						ID: "screen-language-group", Selected: string(screenLanguage.Get()),
						Segments: []kit.Segment{
							{Value: string(i18n.PreferenceSystem), Label: tr("languageSystem")},
							{Value: string(i18n.PreferenceEnglish), Label: englishName},
							{Value: string(i18n.PreferenceChinese), Label: chineseName},
						},
						OnSelect: func(value string) {
							r.settingsSetScreenLanguage(k, screenLanguage, i18n.Preference(value))
						},
					}
				})
			})
		})
		settingsOnComputer(k, "environment", msg("settingsEnvironment"), func() settingsShown {
			value, _ := saved()
			if text := settings.FormatEnvironmentLines(value.ExtraEnvironment); text != "" {
				return settingsShown{Text: text, Mono: true}
			}
			return settingsShown{Text: tr("phoneEnvironmentNone")}
		}, loaded)
	})
}

// settingsShown is what a setting that the phone shows holds, and whether that is
// data, as a path or lines of KEY=value, drawn in the monospaced font, or words.
type settingsShown struct {
	Text string
	Mono bool
}

// settingsOnComputer is a card of a setting that the computer changes and the phone
// shows: its title, what the computer has once it has answered (loaded), which can be
// selected and copied, and where it is changed. It follows shown and loaded.
func settingsOnComputer(k kit.Ctx, icon string, title func() string, shown func() settingsShown, loaded func() bool) {
	cs := k.Colors()
	settingsCard(k, func() {
		// Its icon pulses where the computer says another thing than it did: what it says first is what the card is made with.
		settingsHeaderSaying(k, icon, title, nil, func() settingsSaid { return settingsSaid{text: shown().Text, said: loaded()} })
		ui.Show(loaded, func() {
			ui.DynamicOn(func() bool { return shown().Mono }, func(mono bool) {
				options := []kit.LabelOption{kit.Breakable(), kit.Selectable()}
				if mono {
					options = append(options, kit.Monospace())
				}
				kit.Label(k, func() string { return shown().Text }, kit.Type(kit.BodyMedium), cs.OnSurface, options...)
			})
		})
		kit.Label(k, msg("phoneChangeOnComputer"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
	})
}

// settingsCard is a surface of the settings that holds a field, or a choice, and its
// buttons. It is made where it is called, as the other containers are.
func settingsCard(k kit.Ctx, build func()) {
	ui.Column().Style(k.Background(k.Colors().SurfaceContainer), s.Radius(kit.CornerLarge), s.Padding(16), s.Gap(12), s.Width(s.Fill)).Children(build)
}

// The room in dp that a card of the settings leaves its choice of one, besides the
// width of the window, and what a segment of a choice that shares the width of the
// card has besides its label.
const (
	settingsCardMargins   = 4 * 16
	settingsSegmentsGap   = 2
	settingsSegmentMargin = 2 * 16
)

// settingsChoice is a choice of one in a card of the settings, which group gives. Its
// segments share the width of the card where their labels fit it, and otherwise the
// group is as the width of the card lets kit.ButtonGroup make it, a dropdown at the
// end: large text does not cut a label. It follows group, the width of the window and
// the size of the text.
func settingsChoice(k kit.Ctx, group func() kit.ButtonGroupSpec) {
	c := ui.Current()
	size, safe := c.Size(), c.SafeArea()
	kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
		g := group()
		insets := safe.Get()
		width := size.Get().Width - settingsCardMargins - insets.Left - insets.Right
		n := float32(len(g.Segments))
		share := (width - settingsSegmentsGap*(n-1)) / n
		style := kit.Type(kit.LabelLarge)
		scale := k.TextScale()
		g.Expand = !slices.ContainsFunc(g.Segments, func(segment kit.Segment) bool {
			label, _ := k.Measure(segment.Label, style, scale, 0)
			return label+settingsSegmentMargin > share
		})
		if !g.Expand {
			g.MaxWidth, g.Collapse = width, true
		}
		return g
	})
}

// settingsHeaderSaying is the title of a card that holds a choice, with its icon and, under it, what the choice changes. The icon pulses
// once whenever said, the setting that the card holds as the computer says it (and as the person chose it, until the computer
// answers), changes to another thing than the card was made with (settingsChanged); said is nil where the card holds no setting
// that changes.
func settingsHeaderSaying(k kit.Ctx, icon string, title, help func() string, said func() settingsSaid) {
	cs := k.Colors()
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		el := kit.Icon(k, icon, 24, cs.OnSurfaceVariant, 0)
		if said != nil {
			settingsPulseOn(k, icon, el, said, settingsChanged)
		}
		kit.Label(k, title, kit.Type(kit.TitleMedium), cs.OnSurface, kit.Breakable()).Style(s.Grow(1), s.Shrink(1))
	})
	if help != nil {
		kit.Label(k, help, kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
	}
}

// settingsLeading is the icon at the start of a row of the settings.
func settingsLeading(k kit.Ctx, name string) func(foreground func() kit.Color) {
	return func(foreground func() kit.Color) {
		kit.Icon(k, name, 24, foreground, 0)
	}
}

// settingsSetScreenLanguage changes the language of the screens at once, in which they
// say their texts again in place, and keeps the choice on the phone, so that the next
// start has it too.
func (r *Root) settingsSetScreenLanguage(k kit.Ctx, preference *ui.Signal[i18n.Preference], value i18n.Preference) {
	preference.Set(value)
	applyUILanguage(value)
	if err := saveUILanguage(value); err != nil {
		k.Env.ShowSnackbar(kit.Snack{Text: once("phoneSetUIPrefFailed")})
	}
}

// settingsPutLanguage saves the language of the application: system, english or
// simplifiedChinese; then tells, on the main thread, how it ended, and the reading of the clock of the computer after it (see
// answered).
func (r *Root) settingsPutLanguage(language string, then func(took uint64, err error)) {
	r.Do(func(ctx context.Context) error {
		_, err := r.service.PutSettings(ctx, remote.SettingsPatch{Language: &language})
		took := r.service.SettingsTook()
		r.later(func() { then(took, err) })
		return err
	}, "settingsSaved")
}
