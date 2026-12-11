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

//go:build !windows

package screenshots

import (
	"os"
	"syscall"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt/interrupttest"
)

// outputEnv names the directory of the pictures of TestHelperInterruptedPictures, which is none of its temporary one.
const outputEnv = "SCREENSHOTS_INTERRUPTED_OUTPUT"

func TestHelperInterruptedPictures(t *testing.T) {
	application := interrupttest.Application()
	if application == "" {
		t.Skip("the command of the other test")
	}
	openScreen = func() (screen, error) { return &fakeScreen{}, nil }
	t.Fatalf("the pictures were not interrupted: %v", Run([]string{os.Getenv(outputEnv), application}))
}

// Pictures that are interrupted while the application starts leave neither it, nor its sandbox, nor the folders of the
// projects, which have a fixed name and which the next run would not touch: it failed until somebody removed them.
func TestInterruptedPicturesLeaveNeitherTheApplicationNorTheFoldersOfTheProjects(t *testing.T) {
	interrupttest.WhileStarting(t, "TestHelperInterruptedPictures", syscall.SIGTERM, outputEnv+"="+t.TempDir())
}
