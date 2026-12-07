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

package vfox

import (
	"testing"
	"time"
)

// SetDefaultQueryTimeout makes the deadline of a query whose launch configuration
// leaves it to the default d for the test, so that what happens at the deadline is
// seen without waiting for two minutes.
func SetDefaultQueryTimeout(t testing.TB, d time.Duration) {
	t.Helper()
	before := defaultQueryTimeout
	defaultQueryTimeout = d
	t.Cleanup(func() { defaultQueryTimeout = before })
}
