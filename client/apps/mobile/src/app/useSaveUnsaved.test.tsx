import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { DraftHold } from "@cadenza/app-state";
import type { SyncEngine } from "@cadenza/app-transport";
import { forgetUnsavedCanvases, onCanvasSaved, unsavedCanvases, unsavedOnPhone } from "../features/canvas/unsavedCanvases";
import { fakeClient, fakeSync } from "../test/artifact";
import type { SourceConn } from "./connections";
import { useSaveUnsaved } from "./useSaveUnsaved";

afterEach(() => ["home", "work"].forEach(forgetUnsavedCanvases));

function conn(id: string, signedIn: boolean) {
  const client = fakeClient({ "draft-save": () => ({ id: `d-${id}`, updated_at: 1, revision: 1 }) });
  const source = { id, name: id, url: `https://${id}.example`, addedAt: 0 };
  return { source, signedIn, client, sync: fakeSync() as unknown as SyncEngine } as unknown as SourceConn & { client: typeof client };
}

it("saves text left from before the app closed once it is back, only where the person is signed in", async () => {
  const conns = { home: conn("home", true), work: conn("work", false) };
  for (const c of Object.values(conns)) {
    const content = { title: "Plan", body: `for ${c.source.id}`, files: [] };
    const owner = unsavedCanvases.owner(c.source.id);
    unsavedCanvases.keep(owner, "new", { content, error: null, hold: new DraftHold(c.client) });
  }
  const say = jest.fn();
  const saved = jest.fn();
  const off = onCanvasSaved(saved);
  const { rerender } = await renderHook((p: { ready: boolean }) => useSaveUnsaved(p.ready, conns, say), {
    initialProps: { ready: false },
  });
  await act(async () => undefined);
  expect(conns.home.client.call).not.toHaveBeenCalled();
  await rerender({ ready: true });
  await waitFor(() => expect(say.mock.calls).toEqual([["“Plan” is saved now."]]));
  expect(saved).toHaveBeenCalledTimes(1);
  expect(unsavedOnPhone("home")).toEqual([]);
  expect(conns.work.client.call).not.toHaveBeenCalled();
  expect(unsavedOnPhone("work")).toEqual(["for work"]);
  off();
});
