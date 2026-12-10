/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The end of the session of this browser, which a change that the page itself asked for brings: turning other devices off, moving
// them to another port, revoking the device that the page is connected through. The computer answers the request and ends every
// session, and this page cannot recover by itself: it would say that it reconnects for ever. It says what happened instead, and
// where the browser pairs again (the page of the gateway, which says how).
//
// The session ends from outside too: a device revoked at the application, the application started again, a gateway that is paired
// with another or forgets its instance. Nothing that the page did says so, and the stream of the events, which is where it would
// show, cannot tell it from a connection that broke.

import { api, ApiError, snack } from "./api";
import { t } from "./i18n";
import { setLive, state } from "./state";

/** Says that the session of this browser ended, and why, in a message that stays until it is dismissed or acted on. */
export function sessionEnded(message: string): void {
  state.ended = true;
  // The events of a session that ends stop with it, and the page may have said by now that it reconnects.
  setLive(state.live);
  snack(message, t("pairAgain"), () => (location.href = "/"), true);
}

/**
 * Whether the session of this browser holds, asked with a small call: the stream of the events says nothing of why it ended, as
 * an EventSource reads no status, but a call through api() does. Its 401 sends the page to where the browser pairs again, which
 * says what the state is, and the page notes that the session ended, so that it neither says that it reconnects nor does. An
 * answer of any other status, and none, say nothing of the session: it holds as far as the page can know.
 *
 * While a revocation that this page asked for is on its way it asks nothing: the computer ends what it revokes before it
 * answers, and a call then would send the page away before the answer says what was revoked. The session holds as far as the
 * page knows.
 */
export async function sessionHolds(): Promise<boolean> {
  if (state.revoking) return true;
  try {
    await api("/api/theme");
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      state.ended = true;
      setLive(state.live);
      return false;
    }
  }
  return true;
}
