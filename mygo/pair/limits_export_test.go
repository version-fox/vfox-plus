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

package pair

import "time"

// WithIdleTimeout is options with the time that a connection without a request stays open.
func WithIdleTimeout(options Options, idle time.Duration) Options {
	options.idle = idle
	return options
}

// WithBodyLimits is options with the limits of the bodies of requests.
func WithBodyLimits(options Options, limits BodyLimits) Options {
	options.limits = limits
	return options
}
