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
	"strings"
	"testing"
)

// A field of another type than the one that is read must not hide the message of the answer.
func TestAFieldOfAnotherTypeDoesNotHideTheMessage(t *testing.T) {
	failure := newAPIError(409, []byte(`{"error":"the session is gone","code":5,"params":{"name":"x"}}`))
	if failure.Message != "the session is gone" {
		t.Errorf("message = %q", failure.Message)
	}
}

// A line that is longer than any limit of a scanner does not end the stream of events.
func TestALongEventLineDoesNotEndTheStream(t *testing.T) {
	long := strings.Repeat("e", 200<<10)
	body := "event: environments\ndata: {\"environment\":\"" + long + "\"}\n\n"
	var got []string
	err := readEvents(strings.NewReader(body), func(kind, environment string) {
		got = append(got, kind+"/"+environment)
	}, func(bool) {})
	if err != nil || len(got) != 1 || got[0] != "environments/"+long {
		t.Errorf("err = %v, events = %d", err, len(got))
	}
}
