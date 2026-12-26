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

package app

// The plan of a set of plugins and versions: the computer works it out and runs nothing until the phone applies it, as one
// run that is cancelled and undone as a whole (docs/en/dev/ui-spec.md#plan-a-preview). A preview marks nothing; applying,
// cancelling and undoing mark the tasks, which they queue or end.

import (
	"context"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// PreviewPlanAt asks the computer of place what applying the entries would do. It runs nothing, and an environment whose vfox is
// outdated says it too.
func (s *Service) PreviewPlanAt(ctx context.Context, place Place, entries []remote.PlanEntry) (remote.Plan, error) {
	var plan remote.Plan
	err := s.callIn(&place, func(c *remote.Client) (err error) {
		plan, err = c.PreviewPlan(ctx, entries)
		return err
	})
	return plan, err
}

// ApplyPlanAt has the computer of place queue the plan of the entries as one run, which the answer names for its Cancel and its
// Undo. Once the phone shows another place, it asks nothing and the error is ErrPlaceChanged.
func (s *Service) ApplyPlanAt(ctx context.Context, place Place, entries []remote.PlanEntry) (remote.PlanRun, error) {
	var run remote.PlanRun
	err := s.changeIn(&place, func(c *remote.Client) (err error) {
		run, err = c.ApplyPlan(ctx, entries)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return run, err
}

// CancelPlanAt cancels the tasks of the run of place that have not ended, in the environment of place, whichever the phone shows
// by then (see callThere).
func (s *Service) CancelPlanAt(ctx context.Context, place Place, id string) error {
	err := s.callThere(place, func(c *remote.Client) error {
		_, err := c.CancelPlan(ctx, id)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return err
}

// UndoPlanAt queues what takes back what the tasks of the run of place did, in the environment of place, whichever the phone shows by
// then (see callThere), and returns what the computer says of it: the tasks that take back (Tasks), those of the run that it dealt
// with (Undone), and those that succeeded and are not taken back, with why (Skipped), which the window says, as taking back what is
// not known would take away what the person had.
func (s *Service) UndoPlanAt(ctx context.Context, place Place, id string) (remote.PlanTasks, error) {
	var undo remote.PlanTasks
	err := s.changeThere(place, func(c *remote.Client) (err error) {
		undo, err = c.UndoPlan(ctx, id)
		return err
	})
	if err == nil {
		s.touch(func() { s.markTasksLocked(none) })
	}
	return undo, err
}
