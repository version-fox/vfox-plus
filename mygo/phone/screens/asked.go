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

import "github.com/egoist/mygo/ui"

// asked is a value that the person chose on a switch or among choices, which the control shows at once, until the computer
// says another value than from, which it said as the person chose, or refuses the choice: the control follows what the person
// did, and goes back where the computer does not take it. The choice is over once the computer says another value (see
// followComputer), so that a value changed back later shows as it is.
type asked[T comparable] struct {
	from, to T
	pending  bool
}

// choose shows to on the control of choice, whose computer says now.
func choose[T comparable](choice *ui.Signal[asked[T]], now, to T) {
	choice.Set(asked[T]{from: now, to: to, pending: true})
}

// forget takes the choice back, as the computer refused it.
func forget[T comparable](choice *ui.Signal[asked[T]]) {
	choice.Set(asked[T]{})
}

// chosenValue is what the control of choice shows, whose computer says now.
func chosenValue[T comparable](choice *ui.Signal[asked[T]], now T) T {
	if a := choice.Get(); a.pending && now == a.from {
		return a.to
	}
	return now
}

// said is what the computer says of the value of a control, and whether it says anything.
type said[T comparable] struct {
	value T
	ok    bool
}

// followComputer ends the choice of a control once the computer says another value than it did as the person chose. now
// returns what the computer says, which it follows, and false while the computer says nothing. It is called where the
// control is made, once, with the signal that it keeps.
func followComputer[T comparable](choice *ui.Signal[asked[T]], now func() (T, bool)) {
	ui.Watch(func() said[T] {
		value, ok := now()
		return said[T]{value: value, ok: ok}
	}, func(s, _ said[T]) {
		if a := choice.Peek(); a.pending && s.ok && s.value != a.from {
			forget(choice)
		}
	})
}
