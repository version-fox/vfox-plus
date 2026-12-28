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

import "github.com/egoist/mygo/ui"

// A theme that the application chooses (Env.SetTheme, Env.SetThemes) does not replace the one that the window shows at once, where the
// window shows it and moves: the colours of the shown theme flow into those of the chosen one, as those of the web interface do
// (mygo/web/src/theme-fade.ts), on the same spring, the slow spring of effects, which does not overshoot and settles in about 22 frames
// at 60 Hz, and the window asks for frames only while they flow. What flows is what the components draw with, the palette and the
// layers of the theme (Palette.Mix, Layers.Mix). What the springs, the sizes and the fonts follow, which is the rest of the theme, is
// the chosen theme's from the first frame of the flow, so that what keys on it, as the pictures key on Dark, sees the theme that the
// window goes to, and a window that is to move less moves less at once.
//
// The environment holds the theme that the application chose last (target, Env.Chosen), and the theme that the window shows (theme,
// Env.Theme): the chosen one itself, the same pointer, wherever nothing flows, and while something does, a copy of it in the colours
// between the two (blended). The flow that runs holds the theme that its colours started from.

// themeFlow is the flow of the colours of a window from the theme that it showed as another was chosen to that one.
type themeFlow struct {
	// progress goes from 0 to 1 on the slow spring of effects of the theme that the window heads for, and is at rest at 1 wherever
	// nothing flows.
	progress *ui.Animated
	// from is the theme that the colours of the flow start from: the one that the window showed as the theme was chosen, which is a
	// blend itself where the flow cut another short, so that the colours go on from where they are. to is the theme that they go to.
	// Both are nil where nothing flows.
	from, to *Theme
}

// choose makes t the theme that the window is in, or heads for. The window flows to it where it shows a theme and is allowed to move,
// and takes it at once where it is not: for the first theme that the application chooses, which replaces the one that the environment
// was made with before anything shows it; for a window that is not made yet, or that has painted no frame, which has shown nothing to
// flow from, as the application chooses its theme while the window is made; for a theme that moves nothing (Theme.Still), where the
// desktop asks for less motion too; and for one whose colours are those that the window shows, as another size of text is.
func (e *Env) choose(t *Theme) {
	first := !e.chosen
	e.chosen = true
	if t == e.target.Peek() {
		return
	}
	e.target.Set(t)
	shown := e.theme.Peek()
	if first || !e.flows(shown, t) {
		e.endFlow()
		e.theme.Set(t)
		return
	}
	f := e.flow
	f.from, f.to = shown, t
	// The theme is the chosen one at once but for its colours, which are still those that were shown, and flow from here. The flow starts
	// at rest: it does not keep the speed of the one that it cuts short, which a flow of colours at 60 Hz does not show.
	e.theme.Set(blended(shown, t, 0))
	f.progress.Jump(0)
	f.progress.Animate(1, t.Motion.SlowEffects.Anim())
}

// flows reports whether the window flows from the theme that it shows to t.
func (e *Env) flows(shown, t *Theme) bool {
	if e.ctx == nil || e.flow == nil || !e.painted.Load() {
		return false
	}
	if t.Still(ui.Untrack(e.ctx.Preferences).ReduceMotion) {
		return false
	}
	return !sameLook(shown, t)
}

// sameLook reports whether two themes draw in the same colours, which there is nothing to flow between.
func sameLook(a, b *Theme) bool { return a.Colors == b.Colors && a.Layers == b.Layers }

// blended is the theme that the window shows t of the way from one theme to another: the colours between those of the two, and the
// rest of the second. It makes the copy of a theme that a flow makes in each frame, and nothing else.
func blended(from, to *Theme, t float32) *Theme {
	shown := *to
	shown.Colors = from.Colors.Mix(to.Colors, t)
	shown.Layers = from.Layers.Mix(to.Layers, t)
	return &shown
}

// step shows the theme that is at progress p of the running flow, and the chosen theme itself, the same pointer, once the flow has
// arrived. A frame that comes after the flow was cut short, or after it arrived, shows nothing, nor does the start of the flow, whose
// theme choose has shown already: it would be a second copy of it.
func (e *Env) step(p float32) {
	f := e.flow
	if f == nil || f.to == nil || p <= 0 {
		return
	}
	if p < 1 {
		e.theme.Set(blended(f.from, f.to, p))
		return
	}
	to := f.to
	f.from, f.to = nil, nil
	e.theme.Set(to)
	// The window's own widgets took the colours of the chosen theme as the flow started. Once the flow has arrived they take them again,
	// which paints the window once more: what is drawn from the theme without following it (a shape that reads Ctx.Now as it paints)
	// shows the colours that the flow ends in, and not those of the frame that last painted it. The styles are not resolved again in
	// between, which each frame of the flow would make mygo do.
	e.applyTheme(e.ctx)
}

// endFlow stops the flow that runs, where one does, at the colours that the window shows: the caller shows the theme that it
// takes the window to.
func (e *Env) endFlow() {
	if f := e.flow; f != nil && f.to != nil {
		f.from, f.to = nil, nil
		f.progress.Stop()
	}
}

// applyTheme gives the window's own widgets, the text fields, the scroll bars and the tooltips, the theme that was chosen: the one
// that the application chose (SetTheme), or the two between which mygo chooses as the appearance of the system changes (SetThemes).
// It makes mygo paint the window again, and resolve its styles, so that the flow asks for it as it starts and as it ends, and not in
// each of its frames.
func (e *Env) applyTheme(c *ui.Context) {
	if pair := e.pair.Peek(); pair.light != nil {
		c.SetThemes(pair.light.UI(), pair.dark.UI())
		return
	}
	c.SetTheme(e.target.Peek().UI())
}
