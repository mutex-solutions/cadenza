/** A file of a post whose link gets no answer: the post asks for it again when the server is back, by a new link. */
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { fakeFetch, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { Stream } from "../../../app/test/stream.ts";
import { FilesOf } from "../member/useMembership.ts";
import { PostCard } from "./PostCard.tsx";

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const SHA = "a".repeat(64);
const file = { sha256: SHA, name: "clip.mp4", size: 1, type: "video/mp4" };
const post = { id: "p1", seq: 1, created_at: 0, title: "Plan", attachments: [{ index: 0, file }] };
const lost = () => {
  throw new TypeError("Failed to fetch");
};
const LINK = `/api/v1/files/${SHA}`;
const shown = () => document.querySelector("video")?.getAttribute("src");

beforeEach(() => {
  vi.useFakeTimers();
  // Without one everything counts as on the screen.
  vi.stubGlobal("IntersectionObserver", undefined);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

async function open(of?: string) {
  const server = { down: false, links: 0 };
  const answer = (body: () => object) => () => (server.down ? lost() : { body: body() });
  const signed = answer(() => ({ url: `https://files.test/${++server.links}`, expires: 1, expires_in: 600 }));
  const f = fakeFetch({
    [`GET ${LINK}`]: signed,
    [`GET /api/v1/artifacts/t_9/files/${SHA}`]: signed,
    "GET /api/v1/me": answer(() => ({ owner_id: "o_1", csrf: "test" })),
    "GET /api/v1/events": answer(() => ({ events: [], last: 1 })),
    "GET /api/v1/threads": answer(() => ({ threads: [] })),
  });
  const stream = new Stream();
  const { services } = makeServices({}, { fetch: f.fetch, eventSource: () => stream as unknown as EventSource });
  const asked = () => f.calls.filter((c) => c.url.includes(SHA)).map((c) => c.url.split("?")[0]);
  const show = () =>
    renderWith(
      <FilesOf.Provider value={of ? async () => of : undefined}>
        <PostCard post={post} replies={[]} onViewer={() => {}} pictures={{ onOpen: () => {} }} />
      </FilesOf.Provider>,
      services,
    );
  return { server, sync: services.sync, stream, services, asked, show };
}

it("waits while the server is away and asks once when it answers again", async () => {
  const { server, sync, stream, asked, show } = await open();
  server.down = true;
  void sync.start();
  await tick(15_000);
  expect(sync.getState().connection).toBe("offline");
  const { unmount } = show();
  await tick(10);
  expect(screen.getByText("Can't load this video right now.")).toBeTruthy();
  await tick(8000);
  expect(asked()).toHaveLength(1);
  server.down = false;
  stream.emit("open");
  await tick(30_000);
  expect(sync.getState().connection).not.toBe("offline");
  expect(asked()).toHaveLength(2);
  expect(shown()).toBe("https://files.test/1");
  unmount();
  sync.stop();
});

it("Try again takes a new link, not the one that is remembered, also in somebody else's artifact", async () => {
  const { server, services, asked, show } = await open("t_9");
  server.down = true;
  show();
  await tick(10);
  server.down = false;
  // Another part of the page got a link meanwhile.
  await services.resolveFile(SHA, file.name, "t_9");
  await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Try again: clip.mp4" })));
  await tick(10);
  expect(shown()).toBe("https://files.test/2");
  expect(new Set(asked())).toEqual(new Set([`/api/v1/artifacts/t_9/files/${SHA}`]));
});
