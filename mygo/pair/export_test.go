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

import (
	"context"
	"time"
)

// EndedWithTheDeadline is endedWithTheDeadline.
func EndedWithTheDeadline(ctx context.Context, err error) bool { return endedWithTheDeadline(ctx, err) }

// SeeTheWorkEndFirst makes a request see the end of the work that it waits for before the end of its deadline, as it does where the
// work ends at the instant of the deadline, until the function that it returns is called.
func SeeTheWorkEndFirst() (restore func()) {
	previous := awaiting
	awaiting = func(ctx context.Context, done <-chan struct{}) bool {
		<-ctx.Done()
		<-done
		return true
	}
	return func() { awaiting = previous }
}

// SetPatience makes requests wait for vfox for load, and the start of an environment for margin longer, until the
// function that it returns is called.
func SetPatience(load, margin time.Duration) (restore func()) {
	previousLoad, previousMargin := loadTimeout, startMargin
	loadTimeout, startMargin = load, margin
	return func() { loadTimeout, startMargin = previousLoad, previousMargin }
}

// Routes are the patterns of the routes of the server, and of those that each environment has under
// /api/environments/<id>/, which are written as /api/… there.
func Routes(s *Server) (server, environment []string) {
	return s.routes.Patterns(), s.environmentRoutes.Patterns()
}

// WithClock is options with the time that the links and the sessions go by.
func WithClock(options Options, now func() time.Time) Options {
	options.now = now
	return options
}

// SetHeartbeat makes the streams of events say that they are there every interval, until the function that it returns
// is called.
func SetHeartbeat(interval time.Duration) (restore func()) {
	previous := heartbeat
	heartbeat = interval
	return func() { heartbeat = previous }
}
