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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// The dock of a phone in Chinese says why an undo did not run in Chinese, by the code that the computer gives with the message
// in English; a failure without a code keeps the message of the computer.
func TestTheDockSaysWhyAnUndoThatIsNotRunInTheLanguageOfTheApp(t *testing.T) {
	chinese := func(key string, pairs ...any) string { return i18n.TextIn(i18n.Chinese, key, pairs...) }
	for _, c := range []struct {
		name, message, code, want string
	}{
		{"in use", "not run: it is still in use", "planUndoRunInUse", "未运行：它还在被使用"},
		{"unread", "not run: it could not be checked", "planUndoRunUnread", "未运行：无法核对"},
		{"no code", "vfox exited with code 4", "", "vfox exited with code 4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			task := remote.Task{ID: 7, Status: remote.TaskFailed, ErrorMessage: c.message, ErrorCode: c.code}
			if got := taskInfoBy(chinese, task).Failure(chinese); got != c.want {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}
