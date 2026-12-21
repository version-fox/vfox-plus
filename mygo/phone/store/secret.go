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

package store

import (
	"errors"
	"fmt"
	"sync"

	"github.com/egoist/mygo"
)

// Secrets is the secret storage that a session store keeps its session in. mygo.Secrets is one: on Android it
// encrypts what it keeps with a key of the keystore that never leaves the device.
type Secrets interface {
	// Get returns the secret of key. It is mygo.ErrSecretNotFound where there is none.
	Get(key string) ([]byte, error)
	// Set replaces the secret of key, with the options of mygo.Secrets.Set, if any.
	Set(key string, value []byte, options ...mygo.SecretOptions) error
	// Delete removes the secret of key. Removing none is not an error.
	Delete(key string) error
}

// sessionSecret is the key of the session among the secrets of the app.
const sessionSecret = "session"

// NewSecretSessionStore keeps the session in secrets. before is the store that the app kept it in until then: a
// Load that finds no session in secrets moves that of before there, and before is emptied.
func NewSecretSessionStore(secrets Secrets, before SessionStore) SessionStore {
	return &secretSessionStore{secrets: secrets, before: before}
}

// secretSessionStore is the SessionStore of a secret storage.
type secretSessionStore struct {
	mu      sync.Mutex
	secrets Secrets
	before  SessionStore
}

// Load implements SessionStore.
func (s *secretSessionStore) Load() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, err := s.secrets.Get(sessionSecret)
	switch {
	case errors.Is(err, mygo.ErrSecretNotFound):
		return s.move()
	case errors.Is(err, mygo.ErrSecretInvalidated):
		// As a secret that the key of another device encrypted, on a phone that a backup of the app was restored to:
		// no one can read it again, so it is damaged.
		return "", fmt.Errorf("%w: read the session from the secret storage: %w", ErrCorrupt, err)
	case err != nil:
		// Any other failure, such as a prompt that was dismissed, may succeed when asked again. It is not taken for a
		// damaged session, which the next save would replace.
		return "", fmt.Errorf("read the session from the secret storage: %w", err)
	case len(value) == 0:
		return "", fmt.Errorf("%w: the session is empty", ErrCorrupt)
	}
	// A move that ended after the secret was kept left the session where it was before.
	_ = s.before.Forget()
	return string(value), nil
}

// move takes the session of the store before into the secrets. The caller holds s.mu.
func (s *secretSessionStore) move() (string, error) {
	session, err := s.before.Load()
	if err != nil {
		return "", err
	}
	if err := s.secrets.Set(sessionSecret, []byte(session)); err != nil {
		return "", fmt.Errorf("move the session to the secret storage: %w", err)
	}
	// Where this fails, the next Load empties it.
	_ = s.before.Forget()
	return session, nil
}

// Save implements SessionStore.
func (s *secretSessionStore) Save(session string) error {
	if session == "" {
		return errors.New("an empty session cannot be saved")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.secrets.Set(sessionSecret, []byte(session)); err != nil {
		return fmt.Errorf("keep the session in the secret storage: %w", err)
	}
	return s.before.Forget()
}

// Forget implements SessionStore.
func (s *secretSessionStore) Forget() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(s.secrets.Delete(sessionSecret), s.before.Forget())
}
