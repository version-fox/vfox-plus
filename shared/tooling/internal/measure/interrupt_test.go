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

package measure

import (
	"syscall"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt/interrupttest"
)

func TestHelperInterruptedMeasure(t *testing.T) {
	application := interrupttest.Application()
	if application == "" {
		t.Skip("the command of the other test")
	}
	t.Fatalf("the measurement was not interrupted: %v", Run([]string{application}))
}

// A measurement that is interrupted while the application starts ends it and removes its sandbox.
func TestAnInterruptedMeasurementLeavesNeitherTheApplicationNorItsSandbox(t *testing.T) {
	interrupttest.WhileStarting(t, "TestHelperInterruptedMeasure", syscall.SIGINT)
}
