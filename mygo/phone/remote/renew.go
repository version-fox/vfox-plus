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

package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// WithSession returns the client with another session, over the same connections: what a renewal gives the phone to
// go on with.
func (c *Client) WithSession(session string) *Client {
	other := *c
	other.session = session
	return &other
}

// RenewSession asks the server to replace the session of the client with a new one of the same device (POST
// /api/session/renew), and returns the value of the new session, which WithSession puts to use. The phone stays the
// same device of the computer, with a session that lasts from now.
//
// The computer goes on accepting the session that was replaced for ten minutes, and answers a renewal that carries it
// with the same new session, so that a renewal whose answer was lost, or did not come in time, is asked for again with the
// same client. A server that does not accept the session is ErrUnpaired, and one that has no such route, which is older than
// the phone, is ErrNotFound.
func (c *Client) RenewSession(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/api/session/renew", nil), nil)
	if err != nil {
		return "", fmt.Errorf("remote: make the request: %w", err)
	}
	c.authorize(request)
	response, err := c.client.Do(request)
	if err != nil {
		return "", c.requestError(err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 4<<10))
	if err != nil {
		return "", fmt.Errorf("remote: the answer was interrupted: %w", err)
	}
	if response.StatusCode != http.StatusNoContent {
		return "", newAPIError(response.StatusCode, answer)
	}
	for _, cookie := range response.Cookies() {
		if cookie.Name == sessionCookie && cookie.Value != "" {
			return cookie.Value, nil
		}
	}
	return "", errors.New("remote: the server renewed the session and sent none")
}
