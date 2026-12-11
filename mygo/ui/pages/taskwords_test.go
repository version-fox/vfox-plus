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

package pages_test

import (
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The line under the title of a task in the lists says what the web interface says, in either language: the environment
// where there is more than one, how the task stands, how far its download has come while it runs, and why a failure failed.
func TestTheLineOfATaskInTheListsIsTheOneOfTheWebInterface(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	for name, c := range map[string]struct {
		info     pages.TaskInfo
		en, zhCN string
	}{
		"a task that waits":                {pages.TaskInfo{Task: pages.Task{Status: pages.Queued}, Progress: -1}, "Queued", "排队中"},
		"a task that waits, at the place":  {pages.TaskInfo{Task: pages.Task{Status: pages.Queued}, Place: "Debian", Progress: -1}, "Debian · Queued", "Debian · 排队中"},
		"a task that runs":                 {pages.TaskInfo{Task: pages.Task{Status: pages.Running}, Progress: -1}, "Running", "进行中"},
		"a download under way":             {pages.TaskInfo{Task: pages.Task{Status: pages.Running}, Progress: 0.424}, "Running · 42%", "进行中 · 42%"},
		"a download under way, at a place": {pages.TaskInfo{Task: pages.Task{Status: pages.Running}, Place: "Debian", Progress: 1}, "Debian · Running · 100%", "Debian · 进行中 · 100%"},
		"a task that is done":              {pages.TaskInfo{Task: pages.Task{Status: pages.Succeeded}, Progress: 1}, "Done", "已完成"},
		"a failure with its reason":        {pages.TaskInfo{Task: pages.Task{Status: pages.Failed}, Progress: -1, Error: "no such version"}, "Failed · no such version", "失败 · no such version"},
		"a failure without one":            {pages.TaskInfo{Task: pages.Task{Status: pages.Failed}, Progress: -1}, "Failed", "失败"},
		"a task that was cancelled":        {pages.TaskInfo{Task: pages.Task{Status: pages.Cancelled}, Progress: 0.5}, "Cancelled", "已取消"},
	} {
		if got := c.info.StatusLine(en); got != c.en {
			t.Errorf("%s: %q, want %q", name, got, c.en)
		}
		if got := c.info.StatusLine(zh); got != c.zhCN {
			t.Errorf("%s: %q, want %q", name, got, c.zhCN)
		}
	}
}

// A task that ended is told in a snack bar by what it was, and a failure says why on the line after; what the person
// cancelled themselves is not told, nor is a task that is not over.
func TestTheSnackBarOfATaskThatEndedNamesTheTask(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	done := pages.TaskInfo{Task: pages.Task{Status: pages.Succeeded}, Title: "Install nodejs@24.11.0", Progress: -1}
	failed := pages.TaskInfo{Task: pages.Task{Status: pages.Failed}, Title: "Install nodejs@99", Progress: -1, Error: "no such version"}
	for name, c := range map[string]struct {
		info     pages.TaskInfo
		en, zhCN string
	}{
		"success":               {done, "Install nodejs@24.11.0: done", "Install nodejs@24.11.0：已完成"},
		"failure":               {failed, "Install nodejs@99 failed\nno such version", "Install nodejs@99 失败\nno such version"},
		"a failure without why": {pages.TaskInfo{Task: pages.Task{Status: pages.Failed}, Title: "Update", Progress: -1}, "Update failed", "Update 失败"},
		"cancelled":             {pages.TaskInfo{Task: pages.Task{Status: pages.Cancelled}, Title: "Install go", Progress: -1}, "", ""},
		"queued":                {pages.TaskInfo{Task: pages.Task{Status: pages.Queued}, Title: "Install go", Progress: -1}, "", ""},
		"running":               {pages.TaskInfo{Task: pages.Task{Status: pages.Running}, Title: "Install go", Progress: -1}, "", ""},
	} {
		if got := c.info.Ended(en); got != c.en {
			t.Errorf("%s: %q, want %q", name, got, c.en)
		}
		if got := c.info.Ended(zh); got != c.zhCN {
			t.Errorf("%s: %q, want %q", name, got, c.zhCN)
		}
	}
	// On a computer with more than one environment the title says where it ran.
	done.Place, failed.Place = "Debian", "Debian"
	if got := done.Ended(en); got != "Debian: Install nodejs@24.11.0: done" {
		t.Errorf("%q", got)
	}
	if got := failed.Ended(en); got != "Debian: Install nodejs@99 failed\nno such version" {
		t.Errorf("%q", got)
	}
}
