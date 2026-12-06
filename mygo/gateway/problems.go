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

package gateway

import (
	"errors"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

// problem is what went wrong with what a person asked of a page, said in the words of the page: a code that the catalogue
// of the pages has a sentence for in each language (texts.go, the keys that begin with "p."), and the values that the
// sentence names. The log and the answers of the API say the same in English, from the text of the error.
type problem struct {
	// Code names the sentence.
	Code string
	// Params are the values that the sentence names, each name before its value.
	Params []string
	// Detail is what the system said, which is in English whatever the page is in: the page shows it as it is, marked as English.
	Detail string
	// Hint is the code of a second sentence, for what the person can do about it ("p." and the code are its key).
	Hint string
}

// reason is an error that the pages say in the language of the person. Its text is the English one, which the logs and the
// API have.
type reason struct {
	problem
	text string
}

func (r *reason) Error() string { return r.text }

// newReason is the error with the English text, whose sentence for the pages has the code, with the values that it names.
func newReason(code, text string, params ...string) *reason {
	return &reason{problem: problem{Code: code, Params: params}, text: text}
}

// The sentences of the pages that have no value to name.
const (
	problemLinkNotALink  = "linkNotALink"
	problemLinkScheme    = "linkScheme"
	problemLinkHost      = "linkHost"
	problemLinkIP        = "linkIP"
	problemLinkPort      = "linkPort"
	problemLinkPlainHTTP = "linkPlainHTTP"
	problemLinkRefused   = "linkRefused"
	problemPairingAnswer = "pairingAnswer"
	problemPairingNone   = "pairingNoSession"
	problemTrustNotHTTPS = "trustNotHTTPS"
	problemTrustChanged  = "trustChanged"
	problemTrustNoNames  = "trustNoNames"
	problemFailed        = "failed"
	// problemLoopbackHint is the second sentence of the one about an address that does not answer, for a container.
	problemLoopbackHint = "instanceUnreachable.hint"
)

// problemOf is the problem that an error says. An error that no sentence is made for is said as a failure, with what it says
// as its detail.
func problemOf(err error) problem {
	var unreachable *unreachableError
	var reasoned *reason
	switch {
	case errors.As(err, &unreachable):
		return unreachable.problem()
	case errors.As(err, &reasoned):
		return reasoned.problem
	}
	return problem{Code: problemFailed, Detail: sentence(err.Error())}
}

// problem is why the instance cannot be reached, for the pages: the certificate that is not the one that was trusted, with
// the fingerprints of both, or the address that did not answer, with what the system said and, for the address of a
// container, what a person can do.
func (e *unreachableError) problem() problem {
	if e.refusal.Code == pair.CodeInstanceCertificate {
		return problem{Code: pair.CodeInstanceCertificate, Params: []string{
			"address", e.refusal.Params["address"], "fingerprint", e.refusal.Params["fingerprint"], "trusted", e.refusal.Params["trusted"],
		}}
	}
	found := problem{Code: pair.CodeInstanceUnreachable, Params: []string{"address", e.refusal.Params["address"]}, Detail: e.reason}
	if e.loopback {
		found.Hint = problemLoopbackHint
	}
	return found
}
