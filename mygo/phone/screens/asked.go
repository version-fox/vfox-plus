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
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
)

// asked is a value that the person chose on a switch or among choices, which the control shows at once, until the computer says
// what it makes of the choice: the control follows what the person did, and goes back where the computer does not take it.
// A choice asks the computer for a change (asking), whose end is told (answered).
//
// What the computer says is judged by the answers that come after it took the choice (followComputer): another value than it
// said as the person chose is one, and so is an answer that has the same value, as the computer took the choice and the value
// was changed back before the phone read it. An answer to a read that began before the computer took the choice says what it
// had before, and does not end the choice.
type asked[T comparable] struct {
	from, to T
	pending  bool
	// writing counts the changes that the choices of the control asked of the computer, which it has not answered yet: the
	// choice goes on while they are.
	writing int
	// took says that the computer took one of them, and after is the reading of its clock then (app.Service.ConfigTook), so
	// that an answer which has a greater number (app.Resource.Answer) is one that came after.
	took  bool
	after uint64
}

// asking shows to on the control of choice, whose computer says now, for a choice that asks the computer for a change, whose end
// answered tells: the choice goes on until then, and until an answer that came after the computer took it. Another choice may
// come before the last is answered, as of a switch that is pressed twice: the earlier one that was taken is not forgotten.
func asking[T comparable](choice *ui.Signal[asked[T]], now, to T) {
	a := choice.Peek()
	if !a.pending {
		a = asked[T]{}
	}
	a.from, a.to, a.pending = now, to, true
	a.writing++
	choice.Set(a)
}

// answered ends one of the changes that asking asked of the computer: took is the reading of the clock of the computer after
// the change (app.Service.ConfigTook, WebTook or SettingsTook), and err why it was not taken, nil where it was. One that the computer made
// and could not save (app.Unsaved) was taken all the same. The control
// goes back to what the computer says where it took none of the changes that the choices asked for, and shows the choice
// where it took one, until the computer has answered after it. It is called on the main thread.
func answered[T comparable](choice *ui.Signal[asked[T]], took uint64, err error) {
	a := choice.Peek()
	if !a.pending {
		return
	}
	a.writing = max(0, a.writing-1)
	if err == nil || app.Unsaved(err) {
		a.took, a.after = true, max(a.after, took)
	}
	if a.writing == 0 && !a.took {
		forget(choice)
		return
	}
	choice.Set(a)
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

// said is what the computer says of the value of a control: the value, the number of the answer that said it
// (app.Resource.Answer), and whether it says anything.
type said[T comparable] struct {
	value  T
	answer uint64
	ok     bool
}

// followComputer ends the choice of a control once the computer says another value than it did as the person chose, or has
// answered after it took the change that the choice asked for, and none is asked for still. now returns what the computer
// says, which it follows, and false while the computer says nothing. It is called where the control is made, once, with the
// signal that it keeps.
func followComputer[T comparable](choice *ui.Signal[asked[T]], now func() (value T, answer uint64, ok bool)) {
	type seen struct {
		said   said[T]
		choice asked[T]
	}
	ui.Watch(func() seen {
		value, answer, ok := now()
		return seen{said: said[T]{value: value, answer: answer, ok: ok}, choice: choice.Get()}
	}, func(s, _ seen) {
		a := s.choice
		if !a.pending || a.writing > 0 || !s.said.ok {
			return
		}
		if s.said.value != a.from || a.took && s.said.answer > a.after {
			forget(choice)
		}
	})
}
