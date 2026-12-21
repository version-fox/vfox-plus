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

package store_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/version-fox/vfox-plus/mygo/phone/store"
)

// fakeSecrets is a secret storage in memory. get, set and delete fail with the errors that are set.
type fakeSecrets struct {
	values                 map[string]string
	getErr, setErr, delErr error
}

func (f *fakeSecrets) Get(key string) ([]byte, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	value, ok := f.values[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return []byte(value), nil
}

func (f *fakeSecrets) Set(key string, value []byte, _ ...mygo.SecretOptions) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = string(value)
	return nil
}

func (f *fakeSecrets) Delete(key string) error {
	if f.delErr != nil {
		return f.delErr
	}
	delete(f.values, key)
	return nil
}

func secretStore(t *testing.T) (*fakeSecrets, store.SessionStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.json")
	secrets := &fakeSecrets{}
	return secrets, store.NewSecretSessionStore(secrets, store.NewFileSessionStore(path)), path
}

func requireNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is there: %v", path, err)
	}
}

func TestTheSessionIsKeptInTheSecretStorageAndInNoFile(t *testing.T) {
	secrets, sessions, path := secretStore(t)
	if _, err := sessions.Load(); !errors.Is(err, store.ErrNoSession) {
		t.Fatalf("Load before Save = %v, want ErrNoSession", err)
	}
	if err := sessions.Save(""); err == nil {
		t.Error("an empty session was saved")
	}
	if err := sessions.Save(sampleSession); err != nil {
		t.Fatal(err)
	}
	requireNoFile(t, path)
	if got := secrets.values; len(got) != 1 || got["session"] != sampleSession {
		t.Errorf("the secrets hold %q", got)
	}
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Errorf("Load = %q, %v", got, err)
	}
	if err := sessions.Forget(); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Forget(); err != nil {
		t.Errorf("forgetting nothing: %v", err)
	}
	if _, err := sessions.Load(); !errors.Is(err, store.ErrNoSession) {
		t.Errorf("Load after Forget = %v, want ErrNoSession", err)
	}
}

func TestTheSessionOfTheFileMovesToTheSecretStorage(t *testing.T) {
	secrets, sessions, path := secretStore(t)
	if err := store.NewFileSessionStore(path).Save(sampleSession); err != nil {
		t.Fatal(err)
	}
	// A storage that cannot keep it leaves the file for the next try.
	secrets.setErr = errors.New("the keystore is busy")
	if _, err := sessions.Load(); err == nil || errors.Is(err, store.ErrNoSession) {
		t.Errorf("Load where the storage keeps nothing = %v, want its error", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the file of the session is gone: %v", err)
	}
	secrets.setErr = nil
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Fatalf("Load = %q, %v", got, err)
	}
	requireNoFile(t, path)
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Errorf("Load after the move = %q, %v", got, err)
	}
}

func TestALeftOverFileOfTheSessionIsEmptied(t *testing.T) {
	secrets, sessions, path := secretStore(t)
	secrets.values = map[string]string{"session": sampleSession}
	if err := store.NewFileSessionStore(path).Save("the session before"); err != nil {
		t.Fatal(err)
	}
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Fatalf("Load = %q, %v", got, err)
	}
	requireNoFile(t, path)
	for name, act := range map[string]func() error{
		"Save":   func() error { return sessions.Save(sampleSession) },
		"Forget": sessions.Forget,
	} {
		if err := store.NewFileSessionStore(path).Save("the session before"); err != nil {
			t.Fatal(err)
		}
		if err := act(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		requireNoFile(t, path)
	}
}

func TestASecretThatCannotBeReadIsDamagedAndReplacedBySave(t *testing.T) {
	secrets, sessions, _ := secretStore(t)
	// As on a phone that a backup was restored to, whose keystore has another key.
	secrets.getErr = mygo.ErrSecretInvalidated
	if _, err := sessions.Load(); !errors.Is(err, store.ErrCorrupt) {
		t.Errorf("Load = %v, want ErrCorrupt", err)
	}
	secrets.getErr = nil
	secrets.values = map[string]string{"session": ""}
	if _, err := sessions.Load(); !errors.Is(err, store.ErrCorrupt) {
		t.Errorf("Load of an empty secret = %v, want ErrCorrupt", err)
	}
	if err := sessions.Save(sampleSession); err != nil {
		t.Fatal(err)
	}
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Errorf("Load = %q, %v", got, err)
	}
}

func TestADamagedFileOfTheSessionIsNotMoved(t *testing.T) {
	secrets, sessions, path := secretStore(t)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Load(); !errors.Is(err, store.ErrCorrupt) {
		t.Errorf("Load = %v, want ErrCorrupt", err)
	}
	if len(secrets.values) != 0 {
		t.Errorf("the secrets hold %q", secrets.values)
	}
}

func TestTheErrorsOfTheSecretStorageAreReported(t *testing.T) {
	secrets, sessions, _ := secretStore(t)
	broken := errors.New("the keystore is gone")
	secrets.setErr, secrets.delErr = broken, broken
	if err := sessions.Save(sampleSession); !errors.Is(err, broken) {
		t.Errorf("Save = %v", err)
	}
	if err := sessions.Forget(); !errors.Is(err, broken) {
		t.Errorf("Forget = %v", err)
	}
}

// A failure that may succeed when asked again, such as a prompt that was dismissed, is not a damaged session:
// the next save would replace it, and it is still there.
func TestATransientSecretErrorIsNotDamage(t *testing.T) {
	secrets, sessions, _ := secretStore(t)
	if err := sessions.Save(sampleSession); err != nil {
		t.Fatal(err)
	}
	secrets.getErr = mygo.ErrSecretCanceled
	_, err := sessions.Load()
	if !errors.Is(err, mygo.ErrSecretCanceled) || errors.Is(err, store.ErrCorrupt) {
		t.Errorf("Load = %v, want the cancel and not ErrCorrupt", err)
	}
	secrets.getErr = nil
	if got, err := sessions.Load(); err != nil || got != sampleSession {
		t.Errorf("Load after the prompt = %q, %v", got, err)
	}
}
