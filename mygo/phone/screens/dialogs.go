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

// The dialogs that act on the computer, or on an environment of it. A dialog is
// of what the phone showed as it was opened: where the phone shows something else by
// the time that it is built, as when the computer lists the chosen environment no
// longer and the phone shows the computer instead, or when the phone is paired with
// another computer, the dialog closes. Its buttons would otherwise act on what the
// person did not choose. The dialogs of the pairing, which is how the computer
// changes, are not among them; they use kit.Env.ShowDialog.
//
// A dialog that sends what a person typed in it stays until the computer accepts it
// (see dialogCall).

import (
	"context"
	"errors"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// showDialog opens, as id, a dialog of env about the environment that the phone
// shows (see kit.Env.ShowDialog). It closes once the phone shows another environment
// or computer.
func (r *Root) showDialog(env *kit.Env, id string, build func(c kit.Ctx, close func()) kit.DialogSpec) {
	r.showBoundDialog(env, id, r.place.Get, build)
}

// showComputerDialog is showDialog for a dialog about the computer rather than one of
// its environments, such as the one that chooses the environment: it stays while the
// phone shows another of them.
func (r *Root) showComputerDialog(env *kit.Env, id string, build func(c kit.Ctx, close func()) kit.DialogSpec) {
	r.showBoundDialog(env, id, func() app.Place { return app.Place{Computer: r.place.Get().Computer} }, build)
}

// showBoundDialog opens the dialog, which stays while place, which a binding follows,
// says what it says now. A dialog that closes so reacts to nothing more: its buttons
// do not act on what the person did not choose.
func (r *Root) showBoundDialog(
	env *kit.Env, id string, place func() app.Place, build func(c kit.Ctx, close func()) kit.DialogSpec,
) {
	at := ui.Untrack(place)
	env.ShowDialog(id, func(c kit.Ctx, close func()) kit.DialogSpec {
		ui.Watch(func() bool { return place() != at }, func(moved, _ bool) {
			if moved {
				close()
			}
		})
		return build(c, close)
	})
}

// dialogCall is what a dialog that has the computer do something with what a person
// typed in it keeps of the call: the dialog stays until the computer accepts the
// call, which closes it, and says why where it does not, keeping what was typed. It
// is read and written on the main thread: what the call ends with is posted there.
type dialogCall struct {
	// busy says that a call runs, and problem is why the last call did not do what was
	// asked, "" for none.
	busy    *ui.Signal[bool]
	problem *ui.Signal[string]
	// done says that the computer accepted the last call, and dismissed that the
	// connection to it ended: either closes the dialog.
	done, dismissed bool
	// gone is set once the dialog has closed, so that a refusal is said elsewhere.
	gone bool
	// close closes the dialog, nil until it is made, and ok runs as the computer accepts
	// the call, if it is set.
	close, ok func()
}

// newDialogCall returns the call of a dialog that has asked nothing yet.
func newDialogCall() *dialogCall {
	return &dialogCall{busy: ui.NewSignal(false), problem: ui.NewSignal("")}
}

// errNothingDone ends a call that asked nothing of the computer after all, as when
// the person chose no file: the dialog stays as it is.
var errNothingDone = errors.New("nothing was asked of the computer")

// submit has the computer do what a dialog asks, with call in the background, once at
// a time: the dialog waits for the answer (see dialogCall). The refusal of a call whose
// dialog was closed meanwhile is said in a snack bar. It is called on the main thread.
func (r *Root) submit(form *dialogCall, call func(ctx context.Context) error) {
	if !form.begin() {
		return
	}
	r.Do(func(ctx context.Context) error {
		err := call(ctx)
		r.later(func() {
			if said, _ := form.end(err); said != "" {
				r.env.ShowSnackbar(kit.Snack{Text: said, Keep: app.Unsaved(err), Where: r.failedIn(err)})
			}
		})
		return dismissing(err)
	}, "")
}

// submitTask is submit for a dialog that queues a task, which goes where the dialog was opened,
// and nowhere once the phone shows another place.
func (r *Root) submitTask(form *dialogCall, request remote.TaskRequest) {
	place := r.service.Place()
	r.submit(form, func(ctx context.Context) error {
		_, err := r.service.StartTaskAt(ctx, place, request)
		return err
	})
}

// begin starts a call, and reports false, changing nothing, when one runs already.
func (f *dialogCall) begin() bool {
	if f.busy.Peek() {
		return false
	}
	f.busy.Set(true)
	f.problem.Set("")
	return true
}

// dismissing is the error of a call that ended the connection to the computer, which is
// shown as a notice of the service, and nil for the others, which the dialog says.
func dismissing(err error) error {
	if kind := app.KindOf(err); kind == app.KindUnpaired || kind == app.KindCertificateChanged {
		return err
	}
	return nil
}

// end ends the call that err is the result of. A call that failed is said in the
// dialog, or where the dialog is gone, returned in said; except when the connection to
// the computer ended: then the dialog goes, and the error is returned as notice, to be
// shown as the service's. A call that the app's suspension cancelled says nothing. A
// call that was accepted closes the dialog.
func (f *dialogCall) end(err error) (said string, notice error) {
	f.busy.Set(false)
	defer func() {
		if (f.done || f.dismissed) && f.close != nil {
			f.close()
		}
	}()
	switch {
	case err == nil:
		f.done = true
		if f.ok != nil {
			f.ok()
		}
		return "", nil
	case errors.Is(err, errNothingDone), app.KindOf(err) == app.KindCanceled:
		return "", nil
	case app.Unsaved(err):
		// The computer made the change and could not save the settings: the dialog closes as for a change that was made, without saying that it
		// was saved, and why it was not is said.
		f.done = true
		return sdkErrorTextBy(once, err), nil
	case dismissing(err) != nil:
		f.dismissed = true
		return "", err
	}
	if f.gone {
		return sdkErrorTextBy(once, err), nil
	}
	f.problem.Set(sdkErrorTextBy(once, err))
	return "", nil
}

// edited forgets why the last call failed, once what is typed changes.
func (f *dialogCall) edited() {
	f.problem.Set("")
}

// leave tells the call that its dialog is closing; it is the dialog's OnClose.
func (f *dialogCall) leave() {
	f.gone = true
}
