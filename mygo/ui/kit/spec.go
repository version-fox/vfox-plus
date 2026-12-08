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

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// What the components take, as mygo's properties do: a value, which the component reads once, as it is made, or a
// function, which it follows. A component that has a spec takes the spec so (ButtonSpec, or func() ButtonSpec, which
// ButtonValue allows), a label its text and its colour (Text, Ink). A spec that is a function is followed as a whole: the
// component calls it in a memo, which runs again as what it read changes, and each part of the component follows the field
// that it shows. What the spec builds (Trailing, Content, ...) is built once, as its part is made: a builder is a view.

// Text is what a label shows: a string, which it shows as it is, or a function, signal or memo of one, which it follows.
type Text interface {
	~string | func() string | *ui.Signal[string] | *ui.Memo[string]
}

// textOf is what text gives, as a function that a binding calls.
func textOf[T Text](text T) func() string {
	switch v := any(text).(type) {
	case func() string:
		return v
	case *ui.Signal[string]:
		return v.Get
	case *ui.Memo[string]:
		return v.Get
	case string:
		return func() string { return v }
	}
	plain := fmt.Sprint(text)
	return func() string { return plain }
}

// follow is what spec gives, a T or a func() T, as a function that the bindings of a component call: the value itself, or
// a memo of the function, which runs it once for each change of what it read, however many bindings read it.
func follow[T any](spec any) func() T {
	switch v := spec.(type) {
	case T:
		return func() T { return v }
	case func() T:
		return ui.NewMemoFunc(v, nil).Get
	}
	panic(fmt.Sprintf("kit: a spec of %T", spec))
}

// changes reports whether spec, a T or a func() T, may change: a value does not, and nothing need follow it.
func changes[T any](spec any) bool {
	_, ok := spec.(func() T)
	return ok
}

// peek reads what get gives without following it, for a handler or for what a component decides as it is made.
func peek[T any](get func() T) T { return ui.Untrack(get) }

// peek2 and peek3 read what fn gives without following it, as peek does, for a function of two and three values.
func peek2[A, B any](fn func() (A, B)) (a A, b B) {
	ui.Untrack(func() struct{} {
		a, b = fn()
		return struct{}{}
	})
	return a, b
}

func peek3[A, B, C any](fn func() (A, B, C)) (a A, b B, c C) {
	ui.Untrack(func() struct{} {
		a, b, c = fn()
		return struct{}{}
	})
	return a, b, c
}
