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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/shells"
	"github.com/version-fox/vfox-plus/mygo/internal/fakeshells"
)

// A line that calls vfox by a name that no new terminal finds does not activate it: the shell is not active, and says which
// line to change, with the line that calls vfox by its path, to copy.
func TestAShellWhoseLineCallsVfoxByAnUnknownNameSaysSo(t *testing.T) {
	const line = `eval "$('/home/u/.local/bin/vfox' activate bash)"`
	ta := defaultApp(t)
	finder, ok := ta.shells(env.LocalID).(*fakeshells.Finder)
	if !ok {
		t.Fatalf("%T", ta.shells(env.LocalID))
	}
	finder.Change("bash:/usr/bin/bash", func(s *shells.Shell) {
		s.ActivatedIn = s.File
		s.Notes = []shells.Note{{Kind: shells.NoteNotOnPath, File: s.File, Value: "/home/u/.local/bin", Command: line}}
	})
	<-ta.app.model().Shells.Load()
	ta.until("the shells", func() bool { return ta.text("Bash 5.2.37") })
	ta.button("How to activate Bash")
	ta.mustText("/home/u/.bashrc calls vfox by its name, but new terminals do not find it: its folder, /home/u/.local/bin, is not on their PATH. Change that line to call it by its path:")
	ta.mustText(line)
	ta.button("Copy")
	if len(ta.desktop.copied) != 1 || ta.desktop.copied[0] != line {
		t.Errorf("the line is copied, got %q", ta.desktop.copied)
	}
}
