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

package measureapk

// With --check-plan the paired session goes through the plan of the phone as a person does (docs/en/dev/ui-spec.md#plan-a-preview,
// mygo/phone/screens/plan.go): in the registry of the plugins it picks one that the computer does not have (deno), opens the
// plan with it, previews it, applies it, waits until the tasks that it queued have ended, and undoes it. Nothing but a device
// shows the whole of it: the tests of the screens have no emulator that draws the dialog over the page, hides the page behind
// its keyboard, and polls a computer that runs tasks.
//
// The plugin is added to the plan with no version: the plan is `deno`, which asks for one command (vfox add deno), and undoing it
// asks for the one that takes it back (vfox remove --yes deno). A versioned entry (deno@2.1.4) would ask for the installation
// of the version too, but its text would have to be typed into the field of the dialog, which the tool leaves to the check of
// the palette; the steps are the same.
//
// What each step has to show is what the check asserts, and a screen that does not is kept as the evidence:
//
//	registry       the bar has the button of the plan, and the card of deno has the button that adds it to the plan
//	pick           the bar says "Plan (1)"
//	dialog         the dialog has the title "Preview a plan" and its button "Preview"
//	preview        the preview says that the plan adds deno ("Add deno from ...") and lists the command that adds it, and not
//	               "Nothing to do."
//	apply          the list of tasks has the task "Add plugin deno"
//	done           the message "1 command done." with its button Undo shows (it stays for eight seconds, so the screen is read
//	               without a pause), and the task is done
//	undo           the list of tasks has the task "Remove deno" (the phone says the operations that it does, and not the
//	               plugin: phoneTaskRemovePlugin), and it ends well
//
// The messages are looked for in English and in Chinese, as every check does, though the run is in English.

import (
	"fmt"
	"path/filepath"
	"regexp"
	"time"
)

// The plugin that the plan adds: an official one that the machine of the pictures does not have installed, whose registry has it
// (fakevfox: profileFixtures).
const planPlugin = "deno"

var (
	// planBarLabel is the button of the bar of the registry that opens the plan: "Plan", and "Plan (2)" with two plugins picked.
	planBarLabel   = regexp.MustCompile(`^(Plan|预演)(?: ?[(（]\d+[)）])?$`)
	planBarOneOnly = regexp.MustCompile(`^(Plan \(1\)|预演（1）)$`)
	// planPickLabel is the button of the card of the plugin that adds it to the plan, and planUnpickLabel what it says once it is.
	planPickLabel   = regexp.MustCompile(`^(Add to plan|加入预演) ` + planPlugin + `$`)
	planUnpickLabel = regexp.MustCompile(`^(Remove from plan|移出预演) ` + planPlugin + `$`)
	// planTitleLabel is the title of the dialog of the plan, planPreviewLabel the button of the dialog that previews it, and
	// planApplyLabel the one that applies it.
	planTitleLabel   = regexp.MustCompile(`^(Preview a plan|预演安装计划)$`)
	planPreviewLabel = regexp.MustCompile(`^(Preview|预览)$`)
	planApplyLabel   = regexp.MustCompile(`^(Apply|应用)$`)
	// planAddsLabel is the line of the preview that says that the plan adds the plugin, planCommandLabel the command that adds it
	// (the command of vfox, as the card of the preview prints it), and planNothingLabel what the preview says of a plan that does
	// nothing, which it must not.
	planAddsLabel    = regexp.MustCompile(`^(Add ` + planPlugin + ` from .+|从 .+ 添加 ` + planPlugin + `)$`)
	planCommandLabel = regexp.MustCompile(`\badd\b.*\b` + planPlugin + `$`)
	planNothingLabel = regexp.MustCompile(`^(Nothing to do\.|无需任何操作。)$`)
	// planDoneLabel is the message that says that the one command of the plan is done, and undoLabel its button.
	planDoneLabel = regexp.MustCompile(`^(1 command done\.|已完成 1 条命令。)$`)
	undoLabel     = regexp.MustCompile(`^(Undo|撤销)$`)
	// addTaskLabel and removeTaskLabel are the rows of the list of tasks of the plan and of its undoing, which are named by
	// their title and their status ("Add plugin deno, Done" and "Remove deno, Done"), and the pair that say that they ended well.
	// The titles are those of the phone, which says "Add plugin deno" (taskAddPlugin) and "Remove deno" (phoneTaskRemovePlugin):
	// TestTheTitlesOfTheTasksAreThoseOfTheMessagesOfThePhone holds them to the messages, which a run on an emulator once found
	// out, with a task that was on the screen and was not found.
	addTaskLabel    = regexp.MustCompile(`^(Add plugin|添加插件) ` + planPlugin + `\b`)
	removeTaskLabel = regexp.MustCompile(`^(Remove|移除) ` + planPlugin + `\b`)
	addTaskDone     = regexp.MustCompile(`^(Add plugin|添加插件) ` + planPlugin + `, .*(Done|已完成)`)
	removeTaskDone  = regexp.MustCompile(`^(Remove|移除) ` + planPlugin + `, .*(Done|已完成)`)
	taskFailedLabel = regexp.MustCompile(`, .*(Failed|失败)`)
)

// The controls of the plan, as the pictures name theirs: what the tool taps or waits for, what an error says, and the name that a
// screen without it is kept as.
var (
	planBar       = control{planBarLabel, "button of the plan on the registry", "plan-bar"}
	planPick      = control{planPickLabel, "button that adds " + planPlugin + " to the plan", "plan-pick"}
	planPicked    = control{planBarOneOnly, "button of the plan that says that one plugin is picked", "plan-picked"}
	planPreview   = control{planPreviewLabel, "button that previews the plan", "plan-preview"}
	planAdds      = control{planAddsLabel, "line of the preview that adds " + planPlugin, "plan-adds"}
	planApply     = control{planApplyLabel, "button that applies the plan", "plan-apply"}
	planTaskAdded = control{addTaskLabel, "task that adds " + planPlugin, "plan-task"}
)

const (
	// planPickRows are the rows of the screen that the card of the plugin is scrolled into: under the bar, the search and the
	// filters of the registry, and above the bottom of the screen.
	planPickRowsTop, planPickRowsBottom = 700, 1900
	// planWait is how long the tool waits for the tasks of the plan to end and the message of it to show: the fake vfox takes 20
	// seconds over adding the plugin (phone-flows.sh), so that the screen is being read by the time the message comes, and the app
	// asks every two seconds (planPoll).
	planWait = 90 * time.Second
	// planLook is the pause between two reads of the screen while the message of the plan is waited for: the message stays for eight
	// seconds (mygo/ui/kit: actionTimeout), and a read takes a few of them. planAgain is the pause before the read that follows one
	// that has the button, which only asks whether it has come to rest.
	planLook  = 500 * time.Millisecond
	planAgain = 100 * time.Millisecond
)

// planRunsAndUndoes is --check-plan, as the documentation of this file says.
func (s *session) planRunsAndUndoes(c config) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("plan: %w", err)
		}
	}()
	fmt.Fprintf(s.log, "plan: START: pick %s in the registry, preview the plan, apply it, wait for its tasks, and undo it\n", planPlugin)
	if err := s.openTab(c, "toolchain"); err != nil {
		return err
	}
	if err := s.open(c, registryButton, planBar); err != nil {
		return err
	}
	rows := rows{planPickRowsTop, planPickRowsBottom}
	if _, err := s.scrollTo(c, planPick, rows); err != nil {
		return err
	}
	if err := s.tapAndSettle(c, planPick); err != nil {
		return err
	}
	if shot, picked := s.awaitLabel(planPicked.label, tabTimeout); !picked {
		s.keepDump(c.shots, planPicked.name+"-not-found", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, planPicked.name+"-not-found.png"))
		return fmt.Errorf("the bar of the registry does not say that one plugin is picked within %s: the screen has %s", tabTimeout, labelsOf(shot.elements))
	}
	fmt.Fprintf(s.log, "plan: picked %s in the registry, and the bar says that one plugin is picked\n", planPlugin)

	// The bar opens the dialog of the plan, which has the plugin in its field and a keyboard that comes up with it.
	if err := s.open(c, planPicked, planPreview); err != nil {
		return err
	}
	s.sleep(tabSettle)
	s.hideKeyboard()
	if shot, titled := s.awaitLabel(planTitleLabel, tabTimeout); !titled {
		s.keepDump(c.shots, "plan-dialog-not-found", shot)
		return fmt.Errorf(`the dialog of the plan has no title "Preview a plan": the screen has %s`, labelsOf(shot.elements))
	}
	if err := s.open(c, planPreview, planAdds); err != nil {
		return err
	}
	shot, err := s.dump()
	if err != nil {
		return err
	}
	if !hasLabel(shot.elements, planCommandLabel) || hasLabel(shot.elements, planNothingLabel) {
		s.keepDump(c.shots, "plan-preview-wrong", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "plan-preview-wrong.png"))
		return fmt.Errorf("the preview does not list the command that adds %s, or says that there is nothing to do: the screen has %s", planPlugin, labelsOf(shot.elements))
	}
	s.keepDump(c.shots, "plan-preview", shot)
	_ = s.screenshotTo(filepath.Join(c.shots, "plan-preview.png"))
	fmt.Fprintf(s.log, "plan: the preview says that the plan adds %s, and lists the command that does\n", planPlugin)

	// Applying closes the dialog, queues the plan and opens the list of tasks, where the task of the plan is.
	if err := s.tapAndSettle(c, planApply); err != nil {
		return err
	}
	if _, listed := s.awaitLabel(planTaskAdded.label, tabTimeout); !listed {
		shot, _ := s.dump()
		s.keepDump(c.shots, planTaskAdded.name+"-not-found", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, planTaskAdded.name+"-not-found.png"))
		return fmt.Errorf("the list of tasks has no %s within %s of applying the plan: the screen has %s", planTaskAdded.what, tabTimeout, labelsOf(shot.elements))
	}
	fmt.Fprintf(s.log, "plan: applied: the list of tasks has the task that adds %s\n", planPlugin)

	// The computer runs the task, and the app, which asks every two seconds, says that it is done for eight seconds with the button
	// that undoes it, which comes in with a rise: the screen is read with a short pause between the reads, and Undo is tapped where two
	// reads in a row see it in the same place.
	undo, err := s.awaitUndo(c)
	if err != nil {
		return err
	}
	x, y := undo.center()
	if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
		return err
	}
	fmt.Fprintln(s.log, `plan: the tasks of the plan ended ("1 command done.") and Undo was tapped`)

	// Undoing queues what takes the plugin away, as one more task in the list.
	removed, listed := s.awaitScreen(planWait, func(shot screen) bool { return hasLabel(shot.elements, removeTaskDone) })
	if !listed {
		s.keepDump(c.shots, "plan-undo-not-done", removed)
		_ = s.screenshotTo(filepath.Join(c.shots, "plan-undo-not-done.png"))
		return fmt.Errorf("the list of tasks has no task that removes %s and is done within %s of Undo: the screen has %s", planPlugin, planWait, labelsOf(removed.elements))
	}
	if !hasLabel(removed.elements, addTaskDone) {
		s.keepDump(c.shots, "plan-add-not-done", removed)
		return fmt.Errorf("the task that added %s is not done in the list of tasks: the screen has %s", planPlugin, labelsOf(removed.elements))
	}
	s.keepDump(c.shots, "plan-undone", removed)
	_ = s.screenshotTo(filepath.Join(c.shots, "plan-undone.png"))
	fmt.Fprintf(s.log, "plan: PASS: %s was picked, previewed, applied and added by a task that is done, and Undo took it away by another\n", planPlugin)
	return s.leavePages(c)
}

// awaitUndo reads the screen, with a short pause between the reads, until it has the message that the tasks of the plan are done and
// the button Undo beside it in the same place in two reads in a row, and returns the button. The message of the app comes in with a
// rise on a spring (and Undo pulses as it comes in), so the place that the first read gives is one that it passes on its way: a tap
// there goes to where the button was, and the plan is not undone. A task that failed, or a message that was missed, is an error with
// the screen that says which.
func (s *session) awaitUndo(c config) (element, error) {
	deadline := s.now().Add(planWait)
	var last screen
	// before is the button as the read before had it, and a read that has it in the same place is the one that it is tapped from.
	// There is none where the read before did not have the message and the button, or failed.
	var before *element
	for {
		shot, err := s.dump()
		if err != nil {
			before = nil
		} else {
			last = shot
			undo, ok := lowestClickable(shot.elements, undoLabel)
			if ok && hasLabel(shot.elements, planDoneLabel) {
				if before != nil && before.rect() == undo.rect() {
					s.keepDump(c.shots, "plan-done", shot)
					return undo, nil
				}
				before = &undo
			} else {
				before = nil
			}
			for _, e := range shot.elements {
				if addTaskLabel.MatchString(e.label) && taskFailedLabel.MatchString(e.label) {
					s.keepDump(c.shots, "plan-task-failed", shot)
					_ = s.screenshotTo(filepath.Join(c.shots, "plan-task-failed.png"))
					return element{}, fmt.Errorf("the task that adds %s failed: %q", planPlugin, e.label)
				}
			}
		}
		if !s.now().Before(deadline) {
			s.keepDump(c.shots, "plan-no-undo", last)
			_ = s.screenshotTo(filepath.Join(c.shots, "plan-no-undo.png"))
			missed := ""
			if hasLabel(last.elements, addTaskDone) {
				missed = ": the task is done, so the message that stays for eight seconds was missed"
			}
			return element{}, fmt.Errorf("no message that the plan is done with its Undo within %s%s: the screen has %s", planWait, missed, labelsOf(last.elements))
		}
		pause := planLook
		if before != nil {
			pause = planAgain
		}
		s.sleep(pause)
	}
}

// maxPages is how many pages above the tabs leavePages goes back from at most: the registry, the list of tasks that applying the
// plan opens, and the one that Undo opens over it.
const maxPages = 5

// leavePages goes back from the pages that are above the tabs, as many as there are, to the page of a tab. It presses the key of
// Android once for each page, and only on a screen that shows a page above the tabs (a key on the page of a tab leaves the app), and
// waits for the screen to change before it looks again: goBack, which presses the key again when the screen stays, is for one page,
// and a slow emulator that shows the page of before would have it press for a page that is gone.
func (s *session) leavePages(c config) error {
	for range maxPages {
		shot, found := s.awaitScreen(tabTimeout, func(shot screen) bool { return hasTabBar(shot) || aboveTabs(shot) })
		if !found {
			s.keepDump(c.shots, "leave-not-found", shot)
			_ = s.screenshotTo(filepath.Join(c.shots, "leave-not-found.png"))
			return fmt.Errorf("neither a tab nor a page above the tabs within %s: the screen has %s", tabTimeout, labelsOf(shot.elements))
		}
		if hasTabBar(shot) {
			return nil
		}
		before := labelsOf(shot.elements)
		if _, err := s.adb("shell", "input", "keyevent", keyBack); err != nil {
			return err
		}
		s.sleep(tabSettle)
		s.awaitScreen(openAgain, func(shot screen) bool { return labelsOf(shot.elements) != before })
	}
	shot, _ := s.dump()
	s.keepDump(c.shots, "leave-not-ended", shot)
	return fmt.Errorf("the pages above the tabs do not end after %d times back: the screen has %s", maxPages, labelsOf(shot.elements))
}
