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

package state

import (
	"testing"
	"time"
)

// ShortenPlanAdvisoryWait shortens for the test how long AwaitPlanInputs waits for what only adds notes to a plan: a test
// whose vfox never answers those would keep the whole of it.
func ShortenPlanAdvisoryWait(t *testing.T, wait time.Duration) {
	t.Helper()
	before := planAdvisoryWait
	planAdvisoryWait = wait
	t.Cleanup(func() { planAdvisoryWait = before })
}
