// Somebody else's artifact on the artifact screen, with a fake server that says who is in it. The test file mocks the
// WebView, the bridge key and the area that moves sideways itself.
import { act } from "@testing-library/react-native";
import { jest } from "@jest/globals";
import type { ArtifactSharing, LibraryItem, ThreadView } from "@cadenza/app-transport/api";
import { ArtifactScreen } from "../features/artifact/ArtifactScreen";
import { aQuestion, aReply, aView, fakeClient, fakeShell, fakeSync, inApp, renderInApp } from "./artifact";
import { libItem } from "./library";

export const long = { id: "o_long", handle: "long", name: "Long", server: "cz.test" };
export const thu = { id: "o_thu", handle: "thu", name: "Thu", server: "cz.test" };
const row = (role: string): LibraryItem =>
  libItem("t1", { author: "shared", role, from: long, machine: "", groups: { client: "shared", author: "shared" } });
export const sharing = (role: string): ArtifactSharing => ({
  role,
  owner: long,
  people: [{ person: thu, role: "view", state: "active" } as never],
  links: [],
  copies: [],
});
const ASKED = [
  aQuestion({ id: "q1", post_id: "p1" }),
  aQuestion({ id: "q2", post_id: "p1", text_html: "<p>Which port?</p>", status: "answered", waiting: false }),
];
const ANSWER = aReply({ id: "r1", kind: "answer", question: "q2", choice: "8080", text: "", delivered: true });

interface World {
  role?: string;
  view?: ThreadView;
  listed?: boolean;
  row?: LibraryItem;
  features?: string[];
  answers?: Record<string, (o: unknown) => unknown>;
}

export async function show({ role = "edit", view = aView({ questions: ASKED, replies: [ANSWER] }), listed = true, ...w }: World = {}) {
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    "mention-questions": () => ({ items: [] }),
    sessions: () => ({ sessions: [] }),
    version: () => ({ server: "0.3.10", features: w.features ?? ["questions", "share", "put-back"] }),
    sharing: () => sharing(role),
    ...w.answers,
  });
  const sync = fakeSync({ t1: view });
  const shell = fakeShell();
  Object.assign(shell.sources, { conns: { src1: { client, sync, source: { id: "src1", name: "Home" } } } });
  const libs = { libs: listed ? [{ source: { id: "src1", name: "Home" }, items: [w.row ?? row(role)] }] : [] };
  (shell.sources.library as { getState: () => unknown }).getState = () => libs;
  const files = { get: jest.fn(async () => "https://files.test/x"), keep: jest.fn(async (_: object) => undefined) };
  const onBack = jest.fn();
  const ui = <ArtifactScreen id="t1" sourceName="Home" bar={{ onBack }} />;
  const out = await renderInApp(ui, { client, sync, shell, files });
  await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  /** A change the server tells of, as the sync engine passes it on. */
  const tell = (e: object) => act(async () => sync.onChange.mock.calls.forEach(([f]) => f(e as never)));
  const again = () => out.rerender(inApp(<ArtifactScreen id="t1" sourceName="Home" bar={{ onBack }} />, { client, sync, shell, files }));
  return { client, sync, shell, files, onBack, tell, again };
}
