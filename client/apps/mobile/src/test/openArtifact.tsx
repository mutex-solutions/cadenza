// The artifact screen with a fake server: a view can arrive later, and what was sent can be read back. The test file
// mocks the WebView and the bridge key itself.
import { act, fireEvent, screen } from "@testing-library/react-native";
import { jest } from "@jest/globals";
import { libItem } from "@cadenza/app-state/test/library";
import type { ThreadView } from "@cadenza/app-transport/api";
import { ArtifactScreen } from "../features/artifact/ArtifactScreen";
import type { ReadingPlace } from "../lib/readingPlace";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "./artifact";

type Handlers = Record<string, (o: never) => unknown>;

/** From a server with questions that come together, unless features says it is an old one. */
export async function openArtifact(view: ThreadView, handlers: Handlers = {}, features = ["questions"], place?: ReadingPlace) {
  const listeners = new Set<() => void>();
  // Your own: the phone's list has it.
  let state = { ...fakeSync({ t1: view }).getState(), inbox: [view.thread] };
  const becomes = (patch: Partial<typeof state>) =>
    act(async () => {
      state = { ...state, ...patch };
      for (const f of listeners) f();
    });
  const arrives = (next: ThreadView) => becomes({ threads: { t1: next } });
  const sync = { ...fakeSync(), getState: () => state, subscribe: (f: () => void) => (listeners.add(f), () => void listeners.delete(f)) };
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    version: () => ({ server: "0.3.5", features }),
    answer: () => ({ reply: "r9" }),
    "reply-take-back": () => ({}),
    ...(handlers as Record<string, (o: unknown) => unknown>),
  });
  const shell = fakeShell();
  // The owner's cached library row establishes whose questions these are, even when version is offline.
  const library = { libs: [{ source: { id: "src1", name: "Home" }, items: [libItem("t1")] }] };
  Object.assign(shell.sources.library, { getState: () => library });
  await renderInApp(<ArtifactScreen id="t1" place={place} bar={{ onBack: jest.fn() }} />, {
    client,
    shell,
    sync: sync as unknown as ReturnType<typeof fakeSync>,
  });
  await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  return { client, shell, arrives, becomes, sent: (name: string) => client.call.mock.calls.filter(([n]) => n === name).map(([, o]) => o) };
}

/** What the page tells the app. */
export const pageSays = (msg: object) =>
  fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ ...msg, k: "test-key" }) } });
