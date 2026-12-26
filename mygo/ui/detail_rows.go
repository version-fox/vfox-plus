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
	"slices"

	mui "github.com/egoist/mygo/ui"
)

const (
	// rowsBeyond is how many rows are made beyond each edge of what shows, for assistive technology to read, as mygo's lists make
	// (ListElement.Overscan).
	rowsBeyond = 2
	// rowEstimate is the height, in dp, that a row is taken to have until one has been measured: that of a version at the text's size.
	rowEstimate = 72
)

// nearRows are the rows of a column that is as high as all of them and part of a page that scrolls as a whole, of which only those near what
// shows of the column are made, and the one that has the focus.
//
// The tab of the versions installed is one row of the list of the details, so that it collapses and grows as a whole (detailTab), and a
// plugin may have hundreds of versions, as a java or a node that has been installed from for years, each of whose rows holds about 70 KB
// once made: the list of the details, with a row for each, made them only while they showed. A list of mygo as high as its rows would make
// them a screen beyond what shows, three screens of them in the middle, and Tab would not bring a row that it reaches in such a list into
// view, which the inner list takes the request for. So a Placer places them: what it makes is an element of the page, which Tab, assistive
// technology and the keys of the list of the details reach and scroll to as any other.
type nearRows struct {
	el   mui.Element
	keys func() []string
	// scrollBy scrolls the page that the column is part of by dy dp.
	scrollBy func(dy float32)
	// made are the keys of the rows that are made, in the order of keys, and rows the elements of them. want is where Place gathers them,
	// which it does in every frame in which the page moves.
	made *mui.Signal[[]string]
	rows map[string]mui.Element
	want []string
	// heights are the heights of the rows as last measured. A row that has not been measured is taken to be as high as estimate, the least
	// of those made, the height of a row with nothing more to say than its version.
	heights  map[string]float32
	estimate float32
}

// newNearRows makes the column of the rows of keys, in the view that is being made: row builds the row of a key, and scrollBy scrolls
// the page that the column is part of.
func newNearRows(keys func() []string, scrollBy func(dy float32), row func(key string) mui.Element) mui.Element {
	r := &nearRows{
		keys: keys, scrollBy: scrollBy, made: mui.NewSignalFunc([]string(nil), slices.Equal[[]string]),
		rows: map[string]mui.Element{}, heights: map[string]float32{}, estimate: rowEstimate,
	}
	r.el = mui.Box()
	r.el.Placer(r).Children(func() {
		mui.For(r.made.Get, func(key string) string { return key }, func(key string) { r.rows[key] = row(key) })
	})
	// A version that is installed or removed changes the height of the column, and which rows are near what shows of it.
	mui.Effect(func() {
		keys()
		r.el.Relayout()
	})
	return r.el
}

// height is the height of the row of key: as measured, or the estimate.
func (r *nearRows) height(key string) float32 {
	if h, ok := r.heights[key]; ok {
		return h
	}
	return r.estimate
}

// ContentSize implements mui.Placer: the column is as high as all the rows.
func (r *nearRows) ContentSize() (w, h float32) {
	for _, key := range r.keys() {
		h += r.height(key)
	}
	return 0, h
}

// top is how far the row at i of keys is below the top of the column.
func (r *nearRows) top(keys []string, i int) float32 {
	y := float32(0)
	for _, key := range keys[:i] {
		y += r.height(key)
	}
	return y
}

// measure reads the heights of the rows that are made, within w.
func (r *nearRows) measure(w float32) {
	least := float32(0)
	for key, row := range r.rows {
		if !row.Valid() {
			delete(r.rows, key)
			continue
		}
		_, h := row.MeasureWithin(w, 1e30)
		r.heights[key] = h
		if least == 0 || h < least {
			least = h
		}
	}
	if least > 0 {
		r.estimate = least
	}
}

// Place implements mui.Placer: it places the rows that are made and makes those that what shows of the column has come to, which it is
// asked again for as that changes (Element.Shown).
func (r *nearRows) Place(w, _ float32) {
	shown := r.el.Shown()
	keys := r.keys()
	// The row that stays where it is as the rows made are measured: the first that shows and was measured before, which was on screen, or
	// else the first that shows. A row above it that turns out taller than it was taken to be, or shorter, moves it, and the page is
	// scrolled by as much, so that what shows does not move.
	anchor, was, found := 0, float32(0), false
	for i, top := 0, float32(0); i < len(keys) && top < shown.Y+shown.H; i++ {
		h := r.height(keys[i])
		if top+h > shown.Y {
			_, measured := r.heights[keys[i]]
			if !found || measured {
				anchor, was, found = i, top, true
			}
			if measured {
				break
			}
		}
		top += h
	}
	// The rows made are measured first: where a row goes follows from the heights of those above it.
	r.measure(w)
	if moved := r.top(keys, anchor) - was; shown.H > 0 && moved != 0 {
		r.scrollBy(moved)
	}
	first, last, focused := len(keys), -1, -1
	y := float32(0)
	for i, key := range keys {
		h := r.height(key)
		if row, ok := r.rows[key]; ok {
			row.Place(0, y, w, h)
			if row.FocusWithin() {
				focused = i
			}
		}
		if shown.H > 0 && y+h > shown.Y && y < shown.Y+shown.H {
			first, last = min(first, i), i
		}
		y += h
	}
	// The row with the focus is kept wherever the page is scrolled to, and the rows on either side of it, which Tab goes on to.
	r.want = r.want[:0]
	for i, key := range keys {
		near := last >= 0 && i >= first-rowsBeyond && i <= last+rowsBeyond
		if near || focused >= 0 && i >= focused-1 && i <= focused+1 {
			r.want = append(r.want, key)
		}
	}
	if !slices.Equal(r.want, r.made.Peek()) {
		r.made.Set(slices.Clone(r.want))
		r.el.Relayout()
	}
}
