// Keys pressed before the app can take them: they run once it can, once, and only on the screen they were pressed on.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { forgetKeys, KeyProvider, loadKeys, useKeys, type KeyHandlers } from "./keys.tsx";
import { singleKeysPref } from "./prefs.ts";
import { navigate } from "./router.tsx";
import { libItem, libPage, makeServices, renderWith } from "./test/helpers.tsx";
import "./test/screens.ts";

beforeEach(() => history.replaceState(null, "", "/"));
afterEach(async () => {
  singleKeysPref.set(true);
  await loadKeys();
});

function press(key: string, init: KeyboardEventInit = {}) {
  const e = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...init });
  act(() => void (document.activeElement ?? document.body).dispatchEvent(e));
  return e;
}

/** Opens the app, which says Loading… until the server names who is signed in. */
async function open(signedIn = true) {
  let known = signedIn;
  const answer = Promise.withResolvers<void>();
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, setup_needed: false } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
    "GET /api/v1/me": async () => {
      await answer.promise;
      return known ? { body: { owner_id: "o" } } : { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
    },
    "POST /api/v1/auth/login": () => {
      known = true;
      return { body: { token: "t", expires: 1 } };
    },
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    "GET /api/v1/library": () => libPage([libItem("t1", { title: "Early plan" })]),
  });
  renderWith(<App />, services);
  await screen.findByText("Loading…");
  const signIn = async () => {
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "right" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
  };
  return { signIn, answered: () => act(async () => answer.resolve()) };
}

it.each([true, false])("ctrl K while the app says Loading… goes to the search (single keys on: %s)", async (single) => {
  singleKeysPref.set(single);
  forgetKeys();
  const { answered } = await open();
  // The browser's own search must not open instead.
  expect(press("k", { ctrlKey: true }).defaultPrevented).toBe(true);
  await answered();
  const search = await screen.findByRole("searchbox", { name: "Find an artifact" });
  await waitFor(() => expect(document.activeElement).toBe(search));
});

it("a key pressed while the app says Loading… doesn't run after a sign-in that came between", async () => {
  const { answered, signIn } = await open(false);
  press(",");
  await answered();
  await signIn();
  const search = await screen.findByRole("searchbox", { name: "Find an artifact" });
  press("k", { ctrlKey: true });
  await waitFor(() => expect(document.activeElement).toBe(search));
  expect(location.pathname).toBe("/");
});

/**
 * A screen with a field, in an app that is ready only when it is told. The function it returns tells it, and ends once
 * the early keys had their turn: ctrl K comes after them.
 */
function early(handlers: KeyHandlers) {
  forgetKeys();
  const last = vi.fn();
  let tell = (_: boolean) => {};
  function Screen() {
    useKeys({ ...handlers, search: last });
    return <input aria-label="Name" />;
  }
  function Demo() {
    const [ready, setReady] = useState(false);
    tell = setReady;
    return (
      <KeyProvider ready={ready}>
        <Screen />
      </KeyProvider>
    );
  }
  renderWith(<Demo />, makeServices({}).services);
  return async () => {
    act(() => tell(true));
    press("k", { ctrlKey: true });
    await waitFor(() => expect(last).toHaveBeenCalled());
    expect(last).toHaveBeenCalledTimes(1);
  };
}

it("answer keys only run live, even when their handlers are already mounted", async () => {
  const answer = vi.fn();
  const ready = early({ approve: answer, deny: answer, queue: answer });
  for (const key of ["a", "n", "q"]) press(key);
  await ready();
  expect(answer).not.toHaveBeenCalled();
  for (const key of ["a", "n", "q"]) press(key);
  expect(answer).toHaveBeenCalledTimes(3);
});

it("early navigation runs in order even when a sequence ends with an answer key", async () => {
  const ran: string[] = [];
  const ready = early({
    "go-admin": () => void ran.push("admin"),
    "artifact-next": () => void ran.push("artifact"),
    "question-next": () => void ran.push("question"),
  });
  for (const key of "ga]qgn") press(key);
  await ready();
  expect(ran).toEqual(["admin", "question", "artifact"]);
});

it("an early key doesn't run on another screen than the one it was pressed on", async () => {
  const versions = vi.fn();
  const ready = early({ versions });
  press("v");
  navigate("/settings");
  await ready();
  expect(versions).not.toHaveBeenCalled();
});

it("an early key still counts when the same screen only got another address", async () => {
  history.replaceState(null, "", "/t/t1");
  const versions = vi.fn();
  const ready = early({ versions });
  press("v");
  navigate("/a/t1", { replace: true });
  await ready();
  expect(versions).toHaveBeenCalledTimes(1);
});

it("what is typed into a field early stays text, and a key before it takes nothing away from the field", async () => {
  const versions = vi.fn();
  const ready = early({ versions });
  press("v");
  screen.getByRole("textbox", { name: "Name" }).focus();
  expect(press("v").defaultPrevented).toBe(false);
  await ready();
  expect(versions).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(screen.getByRole("textbox", { name: "Name" }));
});

it("moving to another input and back cancels an early opener even before the keys load", async () => {
  const commands = vi.fn();
  const ready = early({ commands });
  press(":");
  const input = screen.getByRole("textbox", { name: "Name" });
  input.focus();
  press("x");
  input.blur();
  await ready();
  expect(commands).not.toHaveBeenCalled();
});

it("after an early key opened a dialog, the keys that followed don't act on the page under it", async () => {
  const versions = vi.fn();
  function Dialog() {
    const [open, setOpen] = useState(false);
    useKeys({ comment: () => setOpen(true), versions });
    return open ? <div role="dialog" aria-modal="true" aria-label="Comment" /> : null;
  }
  forgetKeys();
  renderWith(
    <KeyProvider>
      <Dialog />
    </KeyProvider>,
    makeServices({}).services,
  );
  press("c");
  press("v");
  await screen.findByRole("dialog", { name: "Comment" });
  expect(versions).not.toHaveBeenCalled();
});

it.each([
  ["a letter", { key: "v" }],
  ["a sign typed with AltGr on Windows", { key: "@", ctrlKey: true, altKey: true }],
])("%s typed into a field early is not looked at again", async (_, init) => {
  const ready = early({});
  const e = new KeyboardEvent("keydown", { ...init, bubbles: true });
  fireEvent(screen.getByRole("textbox", { name: "Name" }), e);
  const looked = vi.spyOn(e, "timeStamp", "get");
  await ready();
  expect(looked).not.toHaveBeenCalled();
});

it("Escape cancels a waiting search and its text before the keys load", async () => {
  const versions = vi.fn();
  const ready = early({ versions });
  press("k", { ctrlKey: true });
  press("v");
  press("Escape");
  expect(press("Enter").defaultPrevented).toBe(false);
  await ready();
  expect(versions).not.toHaveBeenCalled();
});
