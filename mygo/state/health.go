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

// The health of vfox and of the installed SDKs of an environment (`vfox doctor
// --json`, see docs/en/dev/ui-spec.md#overview): when it is asked, and what it
// says of one plugin. It is asked once the overview shows it, and again, if it
// was, after a task, a change of vfox or of its configuration, and when an
// interface refreshes it. A vfox that is too old is never asked.

package state

import (
	"context"
	"slices"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// RefreshDoctor asks vfox for its report again, such as with the refresh of the
// overview. It does nothing while vfox is not ready, which one that is too old
// never is. The result closes once the report is in.
func (m *EnvModel) RefreshDoctor() <-chan struct{} {
	if m.Vfox.Availability() != VfoxReady {
		return closed()
	}
	return m.Doctor.Load()
}

// RefreshDoctorOlderThan refreshes the report that vfox gave longer ago than age,
// such as when the window gets the focus or the application resumes. It does
// nothing for a report that nothing asked for yet, which is asked for when it is
// shown, while one is being read, whose result closes, and while vfox is not
// ready.
func (m *EnvModel) RefreshDoctorOlderThan(age time.Duration) <-chan struct{} {
	switch {
	case m.Vfox.Availability() != VfoxReady:
		return closed()
	case m.Doctor.IsLoading():
		return m.Doctor.EnsureLoaded()
	}
	settled, ok := m.Doctor.Settled()
	if !ok {
		return closed()
	}
	// The clock of the wall tells how long ago it was, also across a suspension of
	// the machine, which the monotonic clock does not count.
	if elapsed := time.Now().Round(0).Sub(settled.Round(0)); elapsed >= 0 && elapsed < age {
		return closed()
	}
	return m.Doctor.Load()
}

// CheckHealth asks vfox for its report of the environment now, for the request of a device that is not the desktop, and returns
// it once it is in, or why it could not be had; ctx ends the wait. It goes through the report that the pages and the notices
// of the environment read (Doctor), so that what it asks for is what they show: a report that is being read is waited for, and
// not read again, which another device that asks at the same time would otherwise end. A vfox that is not ready is asked
// directly, which says why it cannot answer, and so is one whose report is dropped while it is waited for, as when vfox stops
// being ready or the environment is made again: no report is never one that found nothing.
func (m *EnvModel) CheckHealth(ctx context.Context) (vfox.DoctorReport, error) {
	if m.Vfox.Availability() != VfoxReady {
		return m.ignoring(m.Cli.WithContext(ctx).DoctorReport("", ""))
	}
	var done <-chan struct{}
	if m.Doctor.IsLoading() {
		// Another one is under way: that report is the answer.
		done = m.Doctor.EnsureLoaded()
	} else {
		done = m.Doctor.Load()
	}
	for {
		select {
		case <-done:
		case <-ctx.Done():
			return vfox.DoctorReport{}, ctx.Err()
		}
		// A load that a newer one replaced ends without a report: the newer one is waited for.
		if !m.Doctor.IsLoading() {
			break
		}
		done = m.Doctor.EnsureLoaded()
	}
	if err := m.Doctor.Error(); err != nil {
		return vfox.DoctorReport{}, err
	}
	if report, ok := m.Health(); ok {
		return report, nil
	}
	return m.ignoring(m.Cli.WithContext(ctx).DoctorReport("", ""))
}

// ignoring applies the rules of the person to a report that was just read.
func (m *EnvModel) ignoring(report vfox.DoctorReport, err error) (vfox.DoctorReport, error) {
	if err != nil {
		return report, err
	}
	return report.Ignoring(m.IgnoreRules()), nil
}

// Health is the report of vfox as it is shown: with the findings that the person
// ignores marked as ignored (see IgnoreFinding), and false until the report is
// in.
func (m *EnvModel) Health() (vfox.DoctorReport, bool) {
	report, ok := m.Doctor.Value()
	return report.Ignoring(m.IgnoreRules()), ok
}

// IgnoreRules are the findings that the person ignores in the environment.
func (m *EnvModel) IgnoreRules() []vfox.IgnoreRule {
	var rules []vfox.IgnoreRule
	for _, text := range m.Preference().IgnoredFindings {
		if rule, ok := vfox.ParseIgnoreRule(text); ok {
			rules = append(rules, rule)
		}
	}
	return rules
}

// IgnoreFinding hides finding, as `vfox doctor --ignore` names it, from the
// health of the environment until RestoreFinding. It returns the rule, which
// takes it back.
func (m *EnvModel) IgnoreFinding(finding vfox.DoctorFinding) vfox.IgnoreRule {
	rule := vfox.RuleOf(finding)
	if rule.Valid() {
		m.setIgnored(func(rules []string) []string {
			if slices.Contains(rules, rule.String()) {
				return rules
			}
			return append(rules, rule.String())
		})
	}
	return rule
}

// RestoreFinding takes back what IgnoreFinding ignored.
func (m *EnvModel) RestoreFinding(rule vfox.IgnoreRule) {
	m.setIgnored(func(rules []string) []string {
		return slices.DeleteFunc(rules, func(text string) bool { return text == rule.String() })
	})
}

// setIgnored changes the ignored findings of the environment, and tells those
// that show the health, which is not read again.
func (m *EnvModel) setIgnored(change func([]string) []string) {
	m.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.IgnoredFindings = change(slices.Clone(current.IgnoredFindings))
		return current
	})
	m.Doctor.NotifyListeners()
}

// Findings returns what the report of vfox says about the plugin sdk, about one
// version of it when version is not empty, leaving out the ignored findings; it
// is empty until the report is in (see Doctor).
func (m *EnvModel) Findings(sdk, version string) []vfox.DoctorFinding {
	report, _ := m.Health()
	return report.Of(sdk, version)
}

// reloadDoctor reads the report again if it was asked for, so that what changed
// shows. vfox that is not ready is not asked.
func (m *EnvModel) reloadDoctor() {
	if m.Doctor.HasValue() || m.Doctor.Error() != nil || m.Doctor.IsLoading() {
		m.RefreshDoctor()
	}
}
