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
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// What an environment is called, which icon it has and what says what it is.
func TestAnEnvironmentSaysWhatItIs(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	local := pages.Environment{ID: "local", Kind: "local"}
	wsl := pages.Environment{ID: "wsl:Debian", Kind: "wsl", Name: "Debian"}
	box := pages.Environment{ID: "container:0123456789ab", Name: "old", Detail: "debian"}
	host := pages.Environment{ID: "ssh:build", Kind: "ssh", Detail: "me@build.example:2222"}
	for name, c := range map[string]struct {
		e                                      pages.Environment
		called, icon, about, zhCalled, zhAbout string
	}{
		"the computer":              {local, "This computer", "envLocal", "", "这台电脑", ""},
		"a distribution of WSL":     {wsl, "Debian", "envWsl", "WSL distribution", "Debian", "WSL 发行版"},
		"a container that is gone":  {box, "old", "envContainer", "Development container · debian", "old", "开发容器 · debian"},
		"an SSH host with no name":  {host, "ssh:build", "envSsh", "SSH host · me@build.example:2222", "ssh:build", "SSH 主机 · me@build.example:2222"},
		"an environment of no kind": {pages.Environment{ID: "other"}, "other", "envLocal", "", "other", ""},
	} {
		if got := c.e.Called(en); got != c.called {
			t.Errorf("%s: called %q, want %q", name, got, c.called)
		}
		if got := c.e.Called(zh); got != c.zhCalled {
			t.Errorf("%s: 称呼 %q, want %q", name, got, c.zhCalled)
		}
		if got := c.e.Icon(); got != c.icon {
			t.Errorf("%s: icon %q, want %q", name, got, c.icon)
		}
		if got := c.e.About(en); got != c.about {
			t.Errorf("%s: about %q, want %q", name, got, c.about)
		}
		if got := c.e.About(zh); got != c.zhAbout {
			t.Errorf("%s: 说明 %q, want %q", name, got, c.zhAbout)
		}
	}
	// The ID says the kind of an environment that the computer does not list any more.
	if kind := box.KindOf(); kind != "container" || !host.SSH() || wsl.SSH() || !local.Local() || box.Local() {
		t.Errorf("%q", kind)
	}
}

// How an environment is, in words and in the mark that goes with them: what runs, what is connected or being started, and
// what is said of vfox once it was asked.
func TestAnEnvironmentSaysHowItIs(t *testing.T) {
	en, zh := textIn(t, i18n.English), textIn(t, i18n.SimplifiedChinese)
	ready := &pages.Vfox{Availability: pages.VfoxReady, Version: "1.1.0"}
	of := func(a pages.Availability, version string) *pages.Vfox {
		return &pages.Vfox{Availability: a, Version: version}
	}
	local := pages.Environment{ID: "local", Kind: "local", Running: true}
	ssh := pages.Environment{ID: "ssh:build", Kind: "ssh"}
	box := pages.Environment{ID: "container:abc", Kind: "container"}
	with := func(e pages.Environment, change func(*pages.Environment)) pages.Environment { change(&e); return e }
	for name, c := range map[string]struct {
		e      pages.Environment
		en, zh string
		health kit.Health
	}{
		"the computer, not asked yet":            {local, "", "", kit.HealthUnknown},
		"the computer, vfox is ready":            {with(local, func(e *pages.Environment) { e.Vfox = ready }), "vfox 1.1.0", "vfox 1.1.0", kit.HealthGood},
		"the computer, vfox is old":              {with(local, func(e *pages.Environment) { e.Vfox = of(pages.VfoxOutdated, "1.0.13") }), "vfox 1.0.13 is older than 1.1.0: read only", "vfox 1.0.13 低于 1.1.0：只读", kit.HealthWarning},
		"the computer, no vfox":                  {with(local, func(e *pages.Environment) { e.Vfox = of(pages.VfoxNotFound, "") }), "vfox is not installed", "未安装 vfox", kit.HealthError},
		"the computer, vfox is broken":           {with(local, func(e *pages.Environment) { e.Vfox = of(pages.VfoxBroken, "") }), "vfox does not work", "vfox 无法运行", kit.HealthError},
		"the computer, vfox is checked":          {with(local, func(e *pages.Environment) { e.Vfox = of(pages.VfoxChecking, "") }), "Checking vfox…", "正在检查 vfox…", kit.HealthUnknown},
		"vfox that says it is unknown":           {with(local, func(e *pages.Environment) { e.Vfox = of(pages.VfoxUnknown, "") }), "", "", kit.HealthUnknown},
		"a container that is stopped":            {box, "Not running", "未运行", kit.HealthOff},
		"a container that runs, not asked":       {with(box, func(e *pages.Environment) { e.Running = true }), "Running", "运行中", kit.HealthUnknown},
		"a container that is starting":           {with(box, func(e *pages.Environment) { e.Starting = true }), "Starting…", "正在启动…", kit.HealthUnknown},
		"a container with vfox":                  {with(box, func(e *pages.Environment) { e.Running, e.Vfox = true, ready }), "vfox 1.1.0", "vfox 1.1.0", kit.HealthGood},
		"a container that stopped, vfox says so": {with(box, func(e *pages.Environment) { e.Running, e.Vfox = true, of(pages.VfoxStopped, "") }), "Not running", "未运行", kit.HealthOff},
		"an SSH host, not connected":             {ssh, "Not connected", "未连接", kit.HealthOff},
		"an SSH host that is connecting":         {with(ssh, func(e *pages.Environment) { e.Starting = true }), "Connecting…", "正在连接…", kit.HealthUnknown},
		"an SSH host that refused us":            {with(ssh, func(e *pages.Environment) { e.Failure = pages.SSHAuthentication }), "Sign-in failed", "登录失败", kit.HealthError},
		"an SSH host that failed otherwise":      {with(ssh, func(e *pages.Environment) { e.Failure = "something new" }), "Connection failed", "连接失败", kit.HealthError},
		"an SSH host whose vfox fails": {with(ssh, func(e *pages.Environment) {
			e.Running, e.Failure, e.Vfox = true, pages.SSHUnreachable, of(pages.VfoxBroken, "")
		}), "Unreachable", "无法访问", kit.HealthError},
		"an SSH host whose vfox fails, no reason": {with(ssh, func(e *pages.Environment) { e.Running, e.Vfox = true, of(pages.VfoxBroken, "") }), "vfox does not work", "vfox 无法运行", kit.HealthError},
		"an SSH host with vfox":                   {with(ssh, func(e *pages.Environment) { e.Running, e.Vfox = true, ready }), "vfox 1.1.0", "vfox 1.1.0", kit.HealthGood},
	} {
		got, health := c.e.State(en)
		if got != c.en || health != c.health {
			t.Errorf("%s: %q %v, want %q %v", name, got, health, c.en, c.health)
		}
		if got, _ := c.e.State(zh); got != c.zh {
			t.Errorf("%s: %q, want %q", name, got, c.zh)
		}
	}
}

// A task names its environment on a computer with more than one, and not on one that has only its own.
func TestATaskNamesItsEnvironmentWhereThereIsMoreThanOne(t *testing.T) {
	en := textIn(t, i18n.English)
	one := []pages.Environment{{ID: "local", Kind: "local"}}
	two := append(one, pages.Environment{ID: "wsl:Debian", Kind: "wsl", Name: "Debian"})
	for name, c := range map[string]struct {
		listed []pages.Environment
		id     string
		want   string
	}{
		"the computer, alone":                 {one, "", ""},
		"the computer, alone, by its ID":      {one, "local", ""},
		"the computer, among others":          {two, "", "This computer"},
		"another one":                         {two, "wsl:Debian", "Debian"},
		"one that the computer lists no more": {one, "container:abc", "container:abc"},
		"nothing listed yet":                  {nil, "local", ""},
	} {
		if got := pages.TaskPlace(en, c.listed, c.id); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Why an SSH host could not be reached, in a few words, and whether the command that connects in a terminal helps.
func TestWhyAnSSHHostCannotBeReached(t *testing.T) {
	en := textIn(t, i18n.English)
	for reason, c := range map[string]struct {
		short string
		helps bool
	}{
		pages.SSHAuthentication: {"Sign-in failed", true},
		pages.SSHUnknownHostKey: {"Unknown host key", true},
		pages.SSHChangedHostKey: {"Host key changed", true},
		pages.SSHUnreachable:    {"Unreachable", false},
		pages.SSHUnsupported:    {"Unsupported system", false},
		pages.SSHNoClient:       {"ssh not found", false},
		pages.SSHFailed:         {"Connection failed", true},
		"from a newer computer": {"Connection failed", true},
	} {
		if got := pages.SSHShort(en, reason); got != c.short {
			t.Errorf("%s: %q, want %q", reason, got, c.short)
		}
		if got := pages.SSHCommandHelps(reason); got != c.helps {
			t.Errorf("%s: helps %v", reason, got)
		}
	}
}
