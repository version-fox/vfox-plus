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
	"errors"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// A command that an undo leaves as it is because what was there before was not read says why the read failed, after the reason of the
// window, as the state says it in its own message (UndoSkip.Message); a command without such an error says what it said before.
func TestAnUndoThatCouldNotReadWhatWasThereBeforeSaysWhyAfterTheReason(t *testing.T) {
	ta := defaultApp(t)
	read := errors.New("toml: line 3: expected '=' after key")
	withErr := errors.Join(&state.UndoSkippedError{Skipped: []state.UndoSkip{
		{Line: "vfox use --global nodejs@22", Reason: state.UndoUnknown, Err: read},
	}})
	without := errors.Join(&state.UndoSkippedError{Skipped: []state.UndoSkip{
		{Line: "vfox use --global nodejs@22", Reason: state.UndoUnknown},
	}})
	const want = "Not undone: vfox use --global nodejs@22: what was there before was not read"
	if got := ta.app.describeError(without); got != want {
		t.Errorf("without an error: said as %q, want %q", got, want)
	}
	gotWith := ta.app.describeError(withErr)
	if !strings.Contains(gotWith, "what was there before was not read") || !strings.Contains(gotWith, read.Error()) {
		t.Fatalf("with an error: said as %q, want the reason and the error %q", gotWith, read.Error())
	}
	if wantWith := want + ": " + read.Error(); gotWith != wantWith {
		t.Errorf("with an error: said as %q, want %q", gotWith, wantWith)
	}
}
