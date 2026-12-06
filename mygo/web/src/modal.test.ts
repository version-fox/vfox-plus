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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { confirmDlg, dismissConfirm } from "./api";
import { overlaidPage } from "./fake-page";
import { focusInto } from "./modal";
import { closeOverlays, closeSheet, openSheet, sheetOpen } from "./overlay";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

let on: ReturnType<typeof overlaidPage>;

beforeEach(() => {
  vi.useFakeTimers();
  on = overlaidPage();
  vi.stubGlobal("document", on.page);
  vi.stubGlobal("window", globalThis);
});

afterEach(() => {
  closeOverlays();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// Keys that reached the page behind a dialog sent a change of vfox while the dialog was open, which a page that is inert
// takes none of.
describe("a confirmation", () => {
  it("takes the focus from the page, which is inert until it closes and then has it back", async () => {
    const answer = confirmDlg("Uninstall", "22.21.0", "Uninstall", true);
    expect([on.app.inert, on.bar.inert]).toEqual([true, true]);
    // The focus is in the dialog at once, and on Cancel once it is shown.
    expect(on.page.activeElement).toBe(on.confirmation);
    vi.advanceTimersByTime(50);
    expect(on.page.activeElement.id).toBe("dlgCancel");
    on.page.press("Escape");
    await expect(answer).resolves.toBe(false);
    expect([on.app.inert, on.bar.inert]).toEqual([false, false]);
    expect(on.page.activeElement).toBe(on.button);
  });

  it("over a sheet keeps the keys from the sheet, which has the focus back once it closes", async () => {
    openSheet({ title: () => "Install by name", body: () => "" });
    vi.advanceTimersByTime(50);
    expect(on.page.activeElement).toBe(on.field);
    const answer = confirmDlg("Remove", "nodejs", "Remove", true);
    expect(on.sheet.inert).toBe(true);
    dismissConfirm();
    await expect(answer).resolves.toBe(false);
    expect(on.sheet.inert).toBe(false);
    expect(on.app.inert).toBe(true);
    expect(on.page.activeElement).toBe(on.field);
  });
});

describe("a sheet", () => {
  it("takes the focus into itself while it is open, and gives it back", () => {
    const close = openSheet({ title: () => "C library", body: () => "" });
    expect([on.app.inert, on.bar.inert]).toEqual([true, true]);
    expect(on.page.activeElement).toBe(on.dialog);
    close();
    expect([on.app.inert, on.bar.inert]).toEqual([false, false]);
    expect(on.page.activeElement).toBe(on.button);
  });

  it("stays inert behind a confirmation that closes first", () => {
    openSheet({ title: () => "a", body: () => "" });
    void confirmDlg("b", "c", "d", false);
    closeSheet();
    expect(on.app.inert).toBe(true);
    dismissConfirm();
    expect(on.app.inert).toBe(false);
  });
});

// A dialog that sends a request closes when the computer accepts it, which may be after another dialog took its place.
describe("the close that a sheet is given", () => {
  it("closes that sheet, and no other that is open by then", () => {
    let closeFirst = () => {};
    openSheet({ title: () => "Install by name", body: (close) => ((closeFirst = close), "") });
    const closeSecond = vi.fn();
    openSheet({ title: () => "Alias", body: (close) => (closeSecond.mockImplementation(close), "") });
    closeFirst();
    expect(sheetOpen()).toBe(true);
    closeSecond();
    expect(sheetOpen()).toBe(false);
  });

  it("closes the sheet that is open when it is its own", () => {
    let close = () => {};
    openSheet({ title: () => "Alias", body: (given) => ((close = given), "") });
    close();
    expect(sheetOpen()).toBe(false);
  });
});

describe("where the focus goes in a dialog", () => {
  const dialog = (found: Record<string, unknown>) => {
    const element = {
      focus: vi.fn(),
      querySelector: (selector: string) => (selector === "[data-autofocus]" ? found.autofocus : found.first) ?? null,
    };
    focusInto(element as unknown as HTMLElement);
    return element;
  };
  const control = () => ({ focus: vi.fn() });

  it("is what asks for it, else its first control, else itself", () => {
    const [asking, first] = [control(), control()];
    expect(dialog({ autofocus: asking, first }).focus).not.toHaveBeenCalled();
    expect(asking.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(first.focus).not.toHaveBeenCalled();
    dialog({ first });
    expect(first.focus).toHaveBeenCalled();
    expect(dialog({}).focus).toHaveBeenCalled();
  });
});
