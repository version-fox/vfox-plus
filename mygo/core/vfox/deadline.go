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

package vfox

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// vfoxRequestTimeout is how long vfox 1.1.0 waits for an answer of the network
// where its `plugin.http.timeout` does not say otherwise (0s, the default): to
// connect, for the headers of the answer and for the whole of it, in each request
// that the HTTP module of a plugin makes (internal/config/http.go of vfox). The
// setting has no upper bound. vfox reads the registry (`vfox available`) with a
// client of its own that has no limit at all, so that the deadline of the query is
// the only one that a stalled connection meets there.
const vfoxRequestTimeout = 30 * time.Second

// queryAnswers is how many answers of the network a query may wait for, one after
// the other: a search whose plugin fetches several lists does so.
const queryAnswers = 4

// defaultQueryTimeout is DefaultQueryTimeout, which a test makes shorter.
var defaultQueryTimeout = DefaultQueryTimeout

// errQueryDeadline is why a query that took its time was ended.
var errQueryDeadline = errors.New("the query took its time")

// queryDeadline ends a query that took its time (see Client.deadline).
type queryDeadline struct {
	done chan struct{}
	mu   sync.Mutex
	took time.Duration // how long the query may take
}

// deadline ends ctx, with cancel and errQueryDeadline, once the query took limit.
// A limit of zero is defaultQueryTimeout, which follows the setting of vfox: a
// query that reaches it asks vfox for its `plugin.http.timeout`, and goes on until
// queryAnswers times that setting where that is longer, so that a person who has
// vfox wait longer for a slow network has the query wait for it too. Asking only
// then costs no process while the queries answer in time, as nearly all do. A
// query of a client that WithContext made ends with that context as before.
func (c *Client) deadline(ctx context.Context, cancel context.CancelCauseFunc, limit time.Duration) *queryDeadline {
	follow := limit <= 0
	if follow {
		limit = defaultQueryTimeout
	}
	d := &queryDeadline{done: make(chan struct{}), took: limit}
	started := time.Now()
	go func() {
		timer := time.NewTimer(limit)
		defer timer.Stop()
		for {
			select {
			case <-d.done:
				return
			case <-timer.C:
			}
			if follow {
				follow = false
				// vfox answers the question at once; it may take the time of one answer.
				// A setting that vfox takes may be more than a quarter of what a Duration holds.
				if longer := queryAnswers * min(c.requestTimeout(ctx, limit/queryAnswers), math.MaxInt64/queryAnswers); longer > limit {
					d.mu.Lock()
					d.took = longer
					d.mu.Unlock()
					timer.Reset(time.Until(started.Add(longer)))
					continue
				}
			}
			cancel(errQueryDeadline)
			return
		}
	}()
	return d
}

// stop ends the deadline of a query that ended.
func (d *queryDeadline) stop() { close(d.done) }

// limit is how long the query may take: its limit, or the longer one that the
// setting of vfox gave it.
func (d *queryDeadline) limit() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.took
}

// requestTimeout is the `plugin.http.timeout` of vfox: `vfox config
// plugin.http.timeout` prints a duration such as 1m30s on a line of its own, the
// last that it prints. It is zero where vfox keeps its default (0s, which is
// vfoxRequestTimeout), says nothing that is a duration, as a vfox without the
// setting does, or does not answer within limit: the query then keeps its deadline,
// which is made for that default. The question ends with the query.
func (c *Client) requestTimeout(ctx context.Context, limit time.Duration) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	config := c.LaunchConfig()
	output, err := c.runner.Run(config.Executable, []string{"config", "plugin.http.timeout"}, core.ProcessOptions{
		WorkingDirectory: config.NeutralDirectory,
		Environment:      VfoxEnvironment(config, false),
		Context:          ctx,
	})
	if err != nil || output.ExitCode != 0 {
		return 0
	}
	value := strings.TrimSpace(output.Stdout)
	if i := strings.LastIndexAny(value, "\r\n"); i >= 0 {
		value = strings.TrimSpace(value[i+1:])
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0
	}
	return timeout
}
