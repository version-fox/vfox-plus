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

package settings_test

import (
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

// A proxy that is named without a scheme carries the password of the person as one that is named with it does, and a name that has
// PASS or PASSPHRASE as a word is a secret's. Neither is exported, and the variables that only look like them are.
func TestAnExportLeavesOutThePasswordsOfAddressesWithoutAScheme(t *testing.T) {
	current := settings.DefaultSettings()
	current.ExtraEnvironment = map[string]string{ //nolint:gosec // G101: the credentials are the test's own, and what it is about is that they are left out.
		"HTTP_PROXY":       "alice:secret@proxy.example:8080",
		"DB_PASS":          "hunter2",
		"GPG_PASSPHRASE":   "correct-horse",
		"MYSQL_PWD":        "letmein",
		"DB_PWD":           "opensesame",
		"PROXY_LOGIN":      "alice:pa/ss@proxy:8080",
		"BYPASS_LIST":      "localhost",
		"PASSPORT_DIR":     "/opt/passport",
		"WIN_PATH":         `C:\tools\a@b`,
		"REPO_ADDRESS":     "git@github.com:org/repo.git",
		"VFOX_NODE_MIRROR": "https://m.example",
	}
	data, err := settings.Export(current)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, leaked := range []string{"alice", "secret", "hunter2", "correct-horse", "letmein", "opensesame", "pa/ss", "DB_PASS", "GPG_PASSPHRASE", "MYSQL_PWD", "DB_PWD", "PROXY_LOGIN", "HTTP_PROXY"} {
		if strings.Contains(text, leaked) {
			t.Errorf("the export holds %q:\n%s", leaked, text)
		}
	}
	for _, kept := range []string{"BYPASS_LIST", "PASSPORT_DIR", "WIN_PATH", "REPO_ADDRESS", "VFOX_NODE_MIRROR"} {
		if !strings.Contains(text, `"`+kept+`"`) {
			t.Errorf("the export lacks %q:\n%s", kept, text)
		}
	}
}

// The rule of an export is the rule of an import, which reads the same variables (see readVariables).
func TestTheVariablesThatHoldAPasswordOrAPassphrase(t *testing.T) {
	for name, secret := range map[string]bool{
		"DB_PASS": true, "pass": true, "GPG_PASSPHRASE": true, "SSH_PASSPHRASE_FILE": true, "BYPASS_LIST": false, "PASSPORT_DIR": false,
		"PASSPORTS": false, "MYSQL_PWD": true, "DB_PWD": true, "OLDPWD": false, "PWDIR": false,
		// The name says a password; the value tells the working directory of the shell apart (see IsSecretVariable).
		"PWD": true,
	} {
		if got := settings.IsSecretName(name); got != secret {
			t.Errorf("IsSecretName(%q) = %v, want %v", name, got, secret)
		}
	}
	for _, c := range []struct {
		name, value string
		secret      bool
	}{
		{"HTTP_PROXY", "alice:secret@proxy.example:8080", true},
		{"X", "bob:s3cret@registry.corp", true},
		{"HTTP_PROXY", "alice:pa/ss@proxy:8080", true},
		{"HTTP_PROXY", "alice:p?ss#1@proxy.example", true},
		// A proxy that is named by its address, with a port, carries the same credentials as one that is named by its host name.
		{"HTTP_PROXY", "alice:secret@10.0.0.5:3128", true},
		// Known false positive, kept on purpose: `name:value@host.tld` has the shape of `user:password@host` that bob:s3cret@registry.corp
		// has, which must stay secret, so the two cannot be told apart by their shape (see IsSecretVariable).
		{"X", "contact:bob@x.com", true},
		{"X", `C:\tools\a@b`, false},
		{"X", "git@github.com:org/repo.git", false},
		{"X", "root@example.org", false},
		{"X", "https://registry.corp/path?mail=a@b.c", false},
		{"HTTP_PROXY", "proxy.example:8080", false},
		{"X", "/usr/local/bin:/usr/bin", false},
	} {
		if got := settings.IsSecretVariable(c.name, c.value); got != c.secret {
			t.Errorf("IsSecretVariable(%q, %q) = %v, want %v", c.name, c.value, got, c.secret)
		}
	}
}

// A version of a tool that a Windows path names after an @ (C:\vfox\cache\nodejs@22.21.0) is no address with a user, nor is a drive
// letter with a path after it (C:/tools/a@b.c); so their variables are exported, and an address with a user and a port still is not.
func TestAVersionAfterAWindowsPathIsNoAddressWithAUser(t *testing.T) {
	current := settings.DefaultSettings()
	current.ExtraEnvironment = map[string]string{ //nolint:gosec // G101: the credentials are the test's own, and what it is about is that they are left out.
		"VFOX_CACHE_NODE": `C:\vfox\cache\nodejs@22.21.0`,
		"PKG_DIR":         `C:\work\pkg@1.2`,
		"HTTP_PROXY":      "alice:secret@proxy.example:8080",
	}
	data, err := settings.Export(current)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, kept := range []string{`C:\\vfox\\cache\\nodejs@22.21.0`, `C:\\work\\pkg@1.2`} {
		if !strings.Contains(text, kept) {
			t.Errorf("the export lacks %s:\n%s", kept, text)
		}
	}
	for _, leaked := range []string{"alice", "secret", "HTTP_PROXY"} {
		if strings.Contains(text, leaked) {
			t.Errorf("the export holds %q:\n%s", leaked, text)
		}
	}
}

// The address rule of an export, value by value: the host of an address without a scheme is a host name or an address with a port,
// never a version of a tool, and a Windows path is no address.
func TestTheValuesThatAreOrAreNotAddressesWithAUser(t *testing.T) {
	for _, c := range []struct {
		name, value string
		secret      bool
	}{
		{"X", `C:\vfox\cache\nodejs@22.21.0`, false},
		{"X", `C:\work\pkg@1.2`, false},
		{"X", "C:/vfox/cache/nodejs@22.21.0", false},
		{"X", "C:/tools/a@b.c", false},
		{"HTTP_PROXY", "alice:secret@proxy.example:8080", true},
		{"HTTP_PROXY", "alice:secret@10.0.0.1:8080", true},
		{"X", "alice:secret@localhost:8080", true},
	} {
		if got := settings.IsSecretVariable(c.name, c.value); got != c.secret {
			t.Errorf("IsSecretVariable(%q, %q) = %v, want %v", c.name, c.value, got, c.secret)
		}
	}
}

// PWD holds the working directory of the shell, or a password that someone named so: the path is kept, the rest is left out.
func TestPWDIsKeptOnlyWhereItHoldsAPath(t *testing.T) {
	for value, secret := range map[string]bool{
		"": false, "/home/u/work": false, `C:\Users\u`: false, "d:/work": false,
		"hunter2": true, "correct horse": true, "a/b": true,
	} {
		if got := settings.IsSecretVariable("PWD", value); got != secret {
			t.Errorf("IsSecretVariable(PWD, %q) = %v, want %v", value, got, secret)
		}
	}
}
