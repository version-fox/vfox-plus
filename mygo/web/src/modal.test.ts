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

import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { confirmDlg, dismissConfirm } from "./api";
import { computedStyle, overlaidPage } from "./fake-page";
import { focusInto } from "./modal";
import { closeMenu, closeOverlays, closeSheet, openMenu, openSheet, sheetOpen } from "./overlay";
import { type Opener, popIn, popOut, roll, takeOpener, unroll } from "./surfaces";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
// What the dialogs and the menu do as they come and go is surfaces.ts', and has its tests there: the calls are what these read, and they go
// on to the real ones, which play nothing on a page that cannot animate and make the copy that is left behind.
vi.mock("./surfaces", async (original) => {
  const real = await original<typeof import("./surfaces")>();
  return { ...real, popIn: vi.fn(real.popIn), popOut: vi.fn(real.popOut), unroll: vi.fn(real.unroll), roll: vi.fn(real.roll), takeOpener: vi.fn(real.takeOpener) };
});

let on: ReturnType<typeof overlaidPage>;

beforeEach(() => {
  // Their calls are this test's own, and what was queued for the call of a test that failed is not queued for the next.
  for (const spy of [popIn, popOut, unroll, roll, takeOpener] as unknown as Mock[]) {
    const real = spy.getMockImplementation();
    spy.mockReset();
    if (real) spy.mockImplementation(real);
  }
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
  // The button that opens the menu, as far as the menu asks of it.
  const anchor = { getBoundingClientRect: () => ({ top: 0, bottom: 40, left: 0, right: 40 }), setAttribute: () => {}, focus: () => {} } as unknown as Element;

  it("are not those of an input method that composes", () => {
    const menu = on.page.getElementById("menu")!;
    openMenu(anchor, []);
    vi.advanceTimersByTime(0);
    on.page.press("Escape", { isComposing: true });
    expect(menu.classes.has("open")).toBe(true);
    on.page.press("Escape");
    expect(menu.classes.has("open")).toBe(false);
  });

  // "Add project" of the sheet of a group opens a menu over the sheet. The listener of the sheet is older than that of the menu, so it heard
  // the key first, saw no confirmation, and closed the sheet too: the menu was never the only thing that Escape closed.
  it("of a menu over a sheet close the menu with the first Escape, and the sheet with the next", () => {
    const menu = on.page.getElementById("menu")!;
    openSheet({ title: () => "web", body: () => "" });
    openMenu(anchor, []);
    vi.advanceTimersByTime(0);
    on.page.press("Escape");
    expect([menu.classes.has("open"), sheetOpen()]).toEqual([false, true]);
    on.page.press("Escape");
    expect(sheetOpen()).toBe(false);
  });

  it("of a sheet leave the sheet open for an Escape that something else took", () => {
    openSheet({ title: () => "web", body: () => "" });
    on.page.press("Escape", { defaultPrevented: true });
    expect(sheetOpen()).toBe(true);
    on.page.press("Escape");
    expect(sheetOpen()).toBe(false);
  });
});

// The dialogs and the menu come and go on springs (surfaces.ts has the tests of how). Here it is that the page asks them to, in the order
// that they need: opened and with its words when it is asked to come, and still open when it is asked to go (a copy of it is what goes).
describe("the motion of a dialog and of a menu", () => {
  const pressed = (): Opener => ({ element: on.button as unknown as Element, box: { left: 20, top: 700, width: 96, height: 40 } });
  /** Whether the next call of a spy finds the element open: filled in when the call comes, and then goes on to the real function. */
  const openAtCall = (spy: typeof popIn | typeof popOut | typeof roll | typeof unroll) => {
    const seen: boolean[] = [];
    const real = vi.mocked(spy).getMockImplementation() as (...args: unknown[]) => void;
    vi.mocked(spy).mockImplementationOnce(((element: { classes: Set<string> }, ...rest: unknown[]) => {
      seen.push(element.classes.has("open"));
      return real(element, ...rest);
    }) as never);
    return seen;
  };

  it("has a confirmation grow from the control that asked, once it is open, and go back into the control when it is answered", async () => {
    const opener = pressed();
    vi.mocked(takeOpener).mockReturnValueOnce(opener);
    const comes = openAtCall(popIn);
    const goes = openAtCall(popOut);
    const answer = confirmDlg("Uninstall", "22.21.0", "Uninstall", true);
    expect(vi.mocked(popIn).mock.calls.length).toBe(1);
    expect(vi.mocked(popIn).mock.calls[0][0]).toBe(on.scrim);
    expect(vi.mocked(popIn).mock.calls[0][1]).toBe(opener);
    expect(comes).toEqual([true]);
    expect(on.page.getElementById("dlgTitle")!.textContent).toBe("Uninstall");
    expect(vi.mocked(popOut)).not.toHaveBeenCalled();
    on.page.press("Escape");
    await expect(answer).resolves.toBe(false);
    expect(vi.mocked(popOut).mock.calls.length).toBe(1);
    expect(vi.mocked(popOut).mock.calls[0][0]).toBe(on.scrim);
    expect(goes).toEqual([true]);
    expect(on.scrim.classes.has("open")).toBe(false);
  });

  it("has a confirmation that no control asked grow from itself", async () => {
    void confirmDlg("Uninstall", "22.21.0", "Uninstall", true);
    expect(vi.mocked(popIn).mock.calls[0][1]).toBeNull();
    dismissConfirm();
  });

  it("has a sheet grow from the control that opened it, once, and not again where it takes the place of one that is open", () => {
    const opener = pressed();
    vi.mocked(takeOpener).mockReturnValueOnce(opener);
    const comes = openAtCall(popIn);
    openSheet({ title: () => "Install by name", body: () => "" });
    expect(vi.mocked(popIn).mock.calls.length).toBe(1);
    expect(vi.mocked(popIn).mock.calls[0][0]).toBe(on.sheet);
    expect(vi.mocked(popIn).mock.calls[0][1]).toBe(opener);
    expect(comes).toEqual([true]);
    // The sheet that takes its place is the same panel, with other words: it does not come again, and the control that was pressed is used up.
    openSheet({ title: () => "Alias", body: () => "" });
    expect(vi.mocked(popIn).mock.calls.length).toBe(1);
  });

  it("has a sheet that no control opened (a timer, an answer) grow from itself, and go while it is still open", () => {
    const goes = openAtCall(popOut);
    const close = openSheet({ title: () => "C library", body: () => "" });
    expect(vi.mocked(popIn).mock.calls[0][1]).toBeNull();
    expect(vi.mocked(popOut)).not.toHaveBeenCalled();
    close();
    expect(vi.mocked(popOut).mock.calls.length).toBe(1);
    expect(vi.mocked(popOut).mock.calls[0][0]).toBe(on.sheet);
    expect(goes).toEqual([true]);
    expect(on.sheet.classes.has("open")).toBe(false);
    // A second close of what is closed asks for nothing more.
    closeSheet();
    expect(vi.mocked(popOut).mock.calls.length).toBe(1);
  });

  it("has a menu hang from the corner of its anchor, once it is open, and go back into it while it is still open", () => {
    const menu = on.page.getElementById("menu")!;
    Object.assign(menu, { offsetWidth: 240, offsetHeight: 300 });
    vi.stubGlobal("window", { innerWidth: 1280, innerHeight: 800, setTimeout: () => 0 });
    const box = { top: 100, bottom: 140, left: 700, right: 740, width: 40, height: 40 };
    const anchor = { getBoundingClientRect: () => box, setAttribute: () => {}, focus: () => {} } as unknown as Element;
    const comes = openAtCall(unroll);
    const goes = openAtCall(roll);
    openMenu(anchor, [{ icon: "check", label: "Use 4.0.0" }], { alignEnd: true });
    expect(vi.mocked(unroll).mock.calls.length).toBe(1);
    const [hung, from, alignEnd] = vi.mocked(unroll).mock.calls[0];
    expect(hung).toBe(menu);
    expect(from).toBe(box);
    expect(alignEnd).toBe(true);
    expect(comes).toEqual([true]);
    // Placed where it is going to be shown, before it comes: its box is what it grows from.
    expect(menu.style).toMatchObject({ left: "500px", top: "146px" });
    closeMenu();
    expect(vi.mocked(roll).mock.calls.length).toBe(1);
    expect(vi.mocked(roll).mock.calls[0][0]).toBe(menu);
    expect(goes).toEqual([true]);
    expect(menu.classes.has("open")).toBe(false);
    // A menu that is closed is not closed again.
    closeMenu();
    expect(vi.mocked(roll).mock.calls.length).toBe(1);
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
