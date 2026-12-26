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

// A dialog that sends what a person typed in it stays until the computer has accepted it, and where the computer refuses, says
// why and keeps what was typed (docs/en/dev/ui-spec.md, "Confirmations and dialogs"). Closing it first lost the input with
// the reason, which went by in a message of four seconds.

import { inEnvironment, messageOf, showError } from "./api";
import { update } from "./render";
import { state } from "./state";

/** What a dialog that sends a request holds: whether it waits for the computer, why the computer refused, and whether it was closed. */
export interface Sending {
  busy: boolean;
  refusal: string;
  /** Set by the `onClose` of the sheet. */
  closed: boolean;
}

export const notSending = (): Sending => ({ busy: false, refusal: "", closed: false });

/**
 * Sends the request of a dialog and keeps the dialog until the computer has accepted it. `request` answers what the computer
 * refused with, in its words, or null where it took the request; `accepted` then goes on, such as closing the dialog. While the
 * request is under way the button waits (`busy`) and a second press does nothing; a refusal stays in the dialog (`refusal`),
 * which draws it with what was typed. A dialog that was closed meanwhile has no place to say a refusal: it is said in a message,
 * and nothing goes on. The message names the environment that was asked where another one is shown by then, as where the choice of
 * another one closed the dialog; `environment` is null for what is of none, such as the settings of the computer.
 */
export async function sendRequest(
  sending: Sending,
  request: () => Promise<string | null>,
  accepted: () => void,
  environment: string | null = state.environment,
): Promise<void> {
  if (sending.busy) return;
  sending.busy = true;
  sending.refusal = "";
  update();
  let refusal: string | null;
  try {
    refusal = await request();
  } catch (error) {
    refusal = messageOf(error);
  }
  sending.busy = false;
  if (sending.closed) {
    if (refusal !== null) showError(environment === null ? refusal : inEnvironment(environment, refusal));
  } else if (refusal === null) {
    accepted();
  } else {
    sending.refusal = refusal;
  }
  update();
}
