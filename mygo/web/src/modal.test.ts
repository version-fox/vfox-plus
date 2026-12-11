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
import { computedStyle, overlaidPage } from "./fake-page";
import { focusInto } from "./modal";
import { closeOverlays, closeSheet, openMenu, openSheet, sheetOpen } from "./overlay";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

let on: ReturnType<typeof overlaidPage>;

beforeEach(() => {
  vi.useFakeTimers();
  on = overlaidPage();
  vi.stubGlobal("document", on.page);
  vi.stubGlobal("window", globalThis);
  vi.stubGlobal("getComputedStyle", computedStyle);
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

  // Escape that cancels what an input method composes closed the sheet, with what had been typed in it.
  it("stays open for the keys of an input method that composes", () => {
    openSheet({ title: () => "Install by name", body: () => "" });
    on.page.press("Escape", { isComposing: true });
    on.page.press("Escape", { keyCode: 229 });
    expect(sheetOpen()).toBe(true);
    on.page.press("Escape");
    expect(sheetOpen()).toBe(false);
  });

  // The sheet closes at once, and a copy of it moves away in its place, which takes no input and is not read out.
  it("leaves as a copy of itself, which is gone once it moved away", () => {
    const close = openSheet({ title: () => "C library", body: () => "" });
    close();
    expect(on.sheet.classes.has("open")).toBe(false);
    const copy = on.page.body.children[on.page.body.children.indexOf(on.sheet) + 1];
    expect([copy.classes.has("leaving"), copy.inert, copy.getAttribute("aria-hidden"), on.page.getElementById("sheet")]).toEqual([true, true, "true", on.sheet]);
    vi.advanceTimersByTime(1000);
    expect(on.page.body.children).not.toContain(copy);
  });

  // "Add project" of the palette went to the projects and opened its sheet there: what had the focus before was on the page
  // that was left, so that closing the sheet left the focus on the body, and the next Tab started from the top.
  it("gives the focus to the heading of the page where what had it is hidden with its page", () => {
    const heading = on.page.element("heading", on.app);
    on.page.one.set("#pageTitle", heading);
    openSheet({ title: () => "Add project", body: () => "" });
    on.button.shown = false;
    closeSheet();
    expect(on.page.activeElement).toBe(heading);
    expect(heading.tabIndex).toBe(-1);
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

describe("the keys of a menu", () => {
  it("are not those of an input method that composes", () => {
    const menu = on.page.getElementById("menu")!;
    openMenu({ getBoundingClientRect: () => ({ top: 0, bottom: 40, left: 0, right: 40 }), setAttribute: () => {}, focus: () => {} } as unknown as Element, []);
    vi.advanceTimersByTime(0);
    on.page.press("Escape", { isComposing: true });
    expect(menu.classes.has("open")).toBe(true);
    on.page.press("Escape");
    expect(menu.classes.has("open")).toBe(false);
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

// A drag that selects the text of a field and ends outside the dialog fires a click on the scrim, which closed the dialog with what had
// been typed in it.
describe("a press on the scrim", () => {
  // As a browser does it: the press begins on one element and ends on another, and the click is on what holds both.
  const press = (scrim: object, from: unknown, to: unknown) => {
    const element = scrim as unknown as Record<string, ((event: unknown) => void) | null | undefined>;
    element.onpointerdown?.({ target: from });
    element.onpointerup?.({ target: to });
    element.onclick?.({ target: from === to ? from : scrim });
  };

  it("closes a sheet only where it began and ended on the scrim", () => {
    openSheet({ title: () => "Link a directory", body: () => "" });
    press(on.sheet, on.field, on.sheet);
    expect(sheetOpen()).toBe(true);
    press(on.sheet, on.sheet, on.field);
    expect(sheetOpen()).toBe(true);
    press(on.sheet, on.sheet, on.sheet);
    expect(sheetOpen()).toBe(false);
  });

  it("answers no to a confirmation only where it began and ended on the scrim", async () => {
    const answer = confirmDlg("Uninstall", "22.21.0", "Uninstall", true);
    press(on.scrim, on.confirmation, on.scrim);
    press(on.scrim, on.scrim, on.confirmation);
    expect(on.app.inert).toBe(true);
    press(on.scrim, on.scrim, on.scrim);
    await expect(answer).resolves.toBe(false);
    expect(on.app.inert).toBe(false);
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
