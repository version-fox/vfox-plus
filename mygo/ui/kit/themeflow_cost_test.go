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

package kit

// What a frame of the flow of the colours costs on a page as full as the screens of the application are, next to the frame that
// changes the theme at once, which is what a change of the theme cost before the colours flowed (themeflow.go). Neither holds a
// frame to a time: run them to read the numbers,
//
//	go -C mygo test ./ui/kit -run '^$' -bench 'OnAFullPage' -benchtime 200x
//
// Each frame of the flow shows another theme, so that every binding that follows the theme is worked out again and what it draws is
// painted again, as in the frame that changes the theme at once: the flow adds the mix of the palettes and the copy of the theme
// to it, in each of about twenty frames, and the window's own widgets take the theme twice.

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// costPage is a page as full as the screens of the application are: a row of buttons and chips, and a pane of rows that each have an
// icon, two lines of text and a switch.
func costPage(k Ctx) {
	cs := k.Colors()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Padding(8)).Children(func() {
			for i := range 4 {
				Button(k, ButtonSpec{ID: fmt.Sprint("button", i), Kind: ButtonKind(i), Label: fmt.Sprint("Button ", i)})
				FilterChip(k, ChipSpec{ID: fmt.Sprint("chip", i), Label: fmt.Sprint("Chip ", i), Selected: i%2 == 0})
			}
		})
		Pane(k, func() {
			rows := make([]ListItemSpec, 24)
			for i := range rows {
				rows[i] = ListItemSpec{
					ID: i, Title: fmt.Sprint("Row ", i), Subtitle: "What the row is about",
					Leading: func(ink func() Color) { Icon(k, "check", 24, ink, 0) },
					Trailing: func() {
						Switch(k, SwitchSpec{ID: fmt.Sprint("switch", i), On: i%2 == 0, Label: fmt.Sprint("Switch ", i)})
					},
				}
			}
			ListGroup(k, rows)
		})
	})
}

// costFrames runs b.N frames of a window of the page, which change its theme between two as frames are asked for: by flowing, a flow
// of about twenty frames after the other, or at once, one theme in each frame. With paint, each frame is rasterised too, which the
// tester does only where it is asked for the image.
func costFrames(b *testing.B, reduced, paint bool) {
	light, dark := NewTheme(testSeed, false, reduced, 1), NewTheme(testSeed, true, reduced, 1)
	env := testEnv(b, false)
	env.SetTheme(light)
	tester := newTester(b, env, costPage, 480, 900, motionOptions(false))
	tester.Frame()
	next := dark
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !tester.FrameRequested() && !tester.Animating() {
			env.SetTheme(next)
			if next == dark {
				next = light
			} else {
				next = dark
			}
		}
		tester.Frame()
		if paint {
			_ = tester.Image()
		}
	}
}

// BenchmarkAFrameOfTheFlowOnAFullPage is a frame of the flow of the colours: the window goes from light to dark and back as the
// benchmark asks for frames.
func BenchmarkAFrameOfTheFlowOnAFullPage(b *testing.B) { costFrames(b, false, false) }

// BenchmarkAFrameThatChangesTheThemeAtOnceOnAFullPage is the frame in which the window changes its theme without flowing to it, as
// it does where the theme moves nothing: the same bindings are worked out and the same pixels painted as in a frame of the flow.
func BenchmarkAFrameThatChangesTheThemeAtOnceOnAFullPage(b *testing.B) { costFrames(b, true, false) }

// BenchmarkAPaintedFrameOfTheFlowOnAFullPage is a frame of the flow, rasterised.
func BenchmarkAPaintedFrameOfTheFlowOnAFullPage(b *testing.B) { costFrames(b, false, true) }

// BenchmarkAPaintedFrameThatChangesTheThemeAtOnceOnAFullPage is the frame that changes the theme at once, rasterised.
func BenchmarkAPaintedFrameThatChangesTheThemeAtOnceOnAFullPage(b *testing.B) {
	costFrames(b, true, true)
}
