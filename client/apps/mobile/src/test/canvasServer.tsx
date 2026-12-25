// A stand-in server for one canvas and its draft, and what the canvas tests do on the screen.
import { jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { CanvasScreen } from "../features/canvas/CanvasScreen";
import { SAVE_AFTER_MS } from "../features/canvas/useCanvasDraft";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "./artifact";

/** The canvas t1 at version 1, on a server that keeps one draft of it, and an app that hears of changes. */
export function canvasServer() {
  const versions = ["v1"];
  const state = {
    draft: undefined as { id: string; artifact_id?: string; body: string; base_version?: number; revision: number } | undefined,
    publishing: undefined as Promise<void> | undefined,
    by: undefined as object | undefined,
    readers: 1,
    down: false,
    drafts: 0,
  };
  const gone = () => new ApiError("not_found", "draft not found", 404);
  const client = fakeClient({
    "artifact-access": () => ({ readers: state.readers }),
    access: () => ({ level: 4, new_readers: 1 }),
    drafts: () => ({
      drafts: state.draft?.artifact_id ? [{ id: state.draft.id, artifact_id: "t1", title: "Plan" }] : [],
      revisions: true,
    }),
    draft: () => {
      if (!state.draft) throw gone();
      return { title: "Plan", files: [], ...state.draft };
    },
    "thread-view": () => ({
      thread: { title: "Plan" },
      posts: versions.map((summary, i) => ({ seq: i + 1, summary, attachments: [], made_by: state.by })),
    }),
    "draft-save": (o) => {
      if (state.down) throw new ApiError("offline", "Can't reach the server", 0);
      const { id, ...body } = (o as { body: { id?: string; artifact_id?: string; body: string; base_version?: number } }).body;
      if (id && id !== state.draft?.id) throw gone();
      const saved = { ...body, id: id ?? `d${++state.drafts}`, revision: (state.draft?.revision ?? 0) + 1 };
      state.draft = saved;
      return { id: saved.id, updated_at: 1, revision: saved.revision };
    },
    "draft-publish": async (o) => {
      const { signal } = o as { signal?: AbortSignal };
      await Promise.race([state.publishing, new Promise((_, fail) => signal?.addEventListener("abort", () => fail(new Error("aborted"))))]);
      const { base_version } = (o as { query: { base_version?: number } }).query;
      if (base_version && base_version !== versions.length) throw new ApiError("conflict", "newer version", 409, undefined, "t1");
      return { artifact_id: "t1", post_id: "p3", version: versions.push(state.draft?.body ?? "") };
    },
    "draft-discard": (o) => {
      if (state.down) throw new ApiError("offline", "Can't reach the server", 0);
      if ((o as { params: { id: string } }).params.id === state.draft?.id) state.draft = undefined;
    },
  });
  const shell = fakeShell();
  const sync = fakeSync();
  const heard = new Set<(e?: ChangeEvent) => void>();
  sync.onChange.mockImplementation((f) => {
    heard.add(f);
    return () => heard.delete(f);
  });
  /** The app hears of a change; without one, that it was away and caught up. */
  const hears = (e?: ChangeEvent) => act(async () => heard.forEach((f) => f(e)));
  const open = () => renderInApp(<CanvasScreen artifactId="t1" />, { client, shell, sync });
  return { versions, state, shell, client, open, hears };
}
export const arrived = { seq: 9, kind: "post.added", thread: "t1", at: 1 } as ChangeEvent;
export const type = (text: string) => fireEvent.changeText(screen.getByTestId("canvas-body"), text);
export const publish = () => fireEvent.press(screen.getByTestId("canvas-publish"));
export const pause = () => act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
export const scrolls = (node: { type: unknown; parent: unknown } | null): boolean =>
  !!node && (node.type === "RCTScrollView" || scrolls(node.parent as typeof node));
