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

import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, showError } from "./api";
import { notSending, sendRequest } from "./dialog-send";
import { update } from "./render";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), showError: vi.fn() }));
vi.mock("./render", () => ({ update: vi.fn() }));

beforeEach(() => {
  vi.mocked(showError).mockReset();
  vi.mocked(update).mockReset();
});

/** A request that the test answers when it chooses to. */
function pending() {
  let answer!: (refusal: string | null) => void;
  const request = vi.fn(() => new Promise<string | null>((resolve) => (answer = resolve)));
  return { request, answer: (refusal: string | null) => answer(refusal) };
}

// The dialogs closed before the computer answered, so that what a refused request carried was lost with them.
describe("a dialog that sends a request", () => {
  it("waits while the request is under way, and goes on once the computer has accepted it", async () => {
    const sending = notSending();
    const accepted = vi.fn();
    const { request, answer } = pending();
    const sent = sendRequest(sending, request, accepted);
    expect(sending.busy).toBe(true);
    expect(accepted).not.toHaveBeenCalled();
    answer(null);
    await sent;
    expect(sending.busy).toBe(false);
    expect(accepted).toHaveBeenCalledTimes(1);
    expect(sending.refusal).toBe("");
  });

  it("stays, with the reason, where the computer refused it, and does not go on", async () => {
    const sending = notSending();
    const accepted = vi.fn();
    await sendRequest(sending, async () => "A version of go called 1.22.0 is installed already.", accepted);
    expect(sending).toMatchObject({ busy: false, refusal: "A version of go called 1.22.0 is installed already." });
    expect(accepted).not.toHaveBeenCalled();
    expect(showError).not.toHaveBeenCalled();
  });

  it("forgets the reason once it is sent again", async () => {
    const sending = notSending();
    await sendRequest(sending, async () => "refused", vi.fn());
    const { request, answer } = pending();
    const sent = sendRequest(sending, request, vi.fn());
    expect(sending.refusal).toBe("");
    answer(null);
    await sent;
  });

  it("takes a second press while the first is under way for none", async () => {
    const sending = notSending();
    const { request, answer } = pending();
    const first = sendRequest(sending, request, vi.fn());
    await sendRequest(sending, request, vi.fn());
    expect(request).toHaveBeenCalledTimes(1);
    answer(null);
    await first;
  });

  it("says a failure of the request as the reason", async () => {
    const sending = notSending();
    await sendRequest(
      sending,
      async () => {
        throw new ApiError("the computer did not answer", 502);
      },
      vi.fn(),
    );
    expect(sending.refusal).toBe("the computer did not answer");
  });

  // A refusal that comes once the dialog was closed has no dialog to say it in: it is said in a message, and the page does
  // not go on to what only an accepted dialog does.
  it("says a refusal that comes after the dialog was closed in a message", async () => {
    const sending = notSending();
    const accepted = vi.fn();
    const { request, answer } = pending();
    const sent = sendRequest(sending, request, accepted);
    sending.closed = true;
    answer("refused");
    await sent;
    expect(showError).toHaveBeenCalledWith("refused");
    expect(sending.refusal).toBe("");
    expect(accepted).not.toHaveBeenCalled();
  });

  it("does not go on to what an accepted dialog does where it was closed meanwhile", async () => {
    const sending = notSending();
    const accepted = vi.fn();
    const { request, answer } = pending();
    const sent = sendRequest(sending, request, accepted);
    sending.closed = true;
    answer(null);
    await sent;
    expect(accepted).not.toHaveBeenCalled();
    expect(showError).not.toHaveBeenCalled();
  });

  it("draws the dialog again as it starts waiting and as it stops", async () => {
    await sendRequest(notSending(), async () => null, vi.fn());
    expect(update).toHaveBeenCalledTimes(2);
  });
});
