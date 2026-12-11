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

// What needs the person in an environment, and what became of it (mygo/pair/notices.go,
// docs/en/dev/remote-protocol.md#notices). The computer decides it, from what the pages of the environment load, so
// that every device sees the same, and the phone only draws it: a computer with an older vfox+ has no such route and
// answers it with 404, which the phone says (ErrNotFound) and does not work out by itself.

import (
	"context"
	"net/http"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
)

// The marks that Client.MarkNotices makes.
const (
	// MarkRead marks notices that are new as read.
	MarkRead = "read"
	// MarkUnread makes notices that were read new again: the undo of MarkRead.
	MarkUnread = "unread"
)

// Notices is what GET and POST /api/notices answer: the notices of the environment as they stand, in the order that the
// computer has put them in, how many of them are new, and, after a mark, the IDs of the notices that it really changed. The
// events of kind EventNotices tell when the notices change, also when another device marks.
type Notices struct {
	notice.Snapshot
	// Changed are the IDs of the notices whose state the mark changed: an unknown ID, and a notice that already was in the
	// state that the mark asks for, are left out. The opposite mark with exactly these IDs undoes it. It is empty for a read.
	Changed []string `json:"changed"`
}

// noticesRequest is the body of a call that marks notices.
type noticesRequest struct {
	Action string   `json:"action"`
	IDs    []string `json:"ids,omitempty"`
	All    bool     `json:"all,omitempty"`
}

// Notices lists the notices of the environment (GET /api/notices): what needs attention, new and then read, and what
// stopped to, for a while. The computer looks at what its pages have loaded, so it says nothing of what no page asked for.
// A computer with an older vfox+ has no such route, which is ErrNotFound.
func (c *Client) Notices(ctx context.Context) (Notices, error) {
	return result[Notices](ctx, c, http.MethodGet, "/api/notices", nil, nil)
}

// MarkNotices marks notices as read, or makes them new again, and answers the notices as they stand then, with the IDs that
// the mark changed (POST /api/notices). action is MarkRead or MarkUnread. ids name the notices, and all, for MarkRead, every
// notice that is new, which ids then leave out. The computer refuses an action that is neither, all for MarkUnread, no notice
// at all, and a request that a page of another site made.
func (c *Client) MarkNotices(ctx context.Context, action string, ids []string, all bool) (Notices, error) {
	return result[Notices](ctx, c, http.MethodPost, "/api/notices", nil, noticesRequest{Action: action, IDs: ids, All: all})
}
