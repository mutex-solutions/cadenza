import { fireEvent } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useLayoutEffect, useRef } from "react";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { PostCard, sceneOf } from "./PostCard.tsx";

afterEach(() => vi.unstubAllGlobals());

it("goes from a pin to its comment at once for a reader who asks for less motion", () => {
  const slots = [{ name: "goal", block: "text", label: "Goal", value: { md: "x", html: "<p>x</p>" } }];
  const post = { id: "p1", title: "Plan", created_at: 0, attachments: [{ index: 0, template: "t", data: { template: "t", slots } }] };
  const reply = { id: "r1", thread: "t", kind: "comment", created_at: 0, delivered: false, spot: { attachment: 0, block: "goal" } };
  const { services } = makeServices({});
  const { container } = renderWith(
    <>
      <PostCard post={post as unknown as PostView} replies={[reply as ReplyView]} onViewer={() => {}} pictures={{ onOpen: () => {} }} />
      <div id="reply-r1" />
    </>,
    services,
  );
  const moves: unknown[] = [];
  document.getElementById("reply-r1")!.scrollIntoView = (to) => void moves.push((to as ScrollIntoViewOptions).behavior);
  for (const less of [false, true]) {
    vi.stubGlobal("matchMedia", (q: string) => ({ matches: less && q === "(prefers-reduced-motion: reduce)" }));
    fireEvent.click(container.querySelector(".cz-marker")!);
  }
  expect(moves).toEqual(["smooth", "auto"]);
});

it("shows a drawing once, with its words and the picture's pin target", () => {
  const png = { sha256: "p", name: "a.png", size: 1, type: "image/png" };
  const file = {
    ...png,
    name: "a.excalidraw",
    sha256: "j",
    type: "application/vnd.excalidraw+json",
    drawing: { shapes: 1, svg: "s", png: "p" },
  };
  const post = {
    id: "p1",
    seq: 1,
    created_at: 0,
    title: "Flow",
    summary: "Tiếng Việt",
    attachments: [
      { index: 0, file: png },
      { index: 1, file },
    ],
  };
  const { container } = renderWith(
    <PostCard post={post} replies={[]} onViewer={() => {}} pictures={{ onOpen: () => {} }} />,
    makeServices({}).services,
  );
  expect(container.querySelectorAll(".cz-attachment")).toHaveLength(1);
  expect(container.querySelector('[data-index="0"] .cz-pick-area img')?.getAttribute("alt")).toBe(post.summary);
});

it("takes a drawing's scene, not a picture that is named like one", () => {
  const picture = { sha256: "p", name: "a.excalidraw", size: 1, type: "image/png" };
  const file = { ...picture, sha256: "j", type: "application/octet-stream" };
  const attachments = [picture, file].map((f, index) => ({ index, file: f }));
  expect(sceneOf({ id: "p1", attachments } as unknown as PostView, true)?.sha256).toBe("j");
});

it("shows a picture in the text that is named like a drawing", async () => {
  const picture = { sha256: "p", name: "a.excalidraw", size: 1, type: "image/png" };
  const summary_html = '<p>Look</p><img src="cadenza-file:p" alt="A">';
  const post = { id: "p1", seq: 1, created_at: 0, title: "Plan", summary_html, attachments: [{ index: 0, file: picture }] };
  const { services } = makeServices({});
  const asked: string[] = [];
  services.resolveFile = async (hash) => (asked.push(hash), "https://files.test/a.png");
  const { container } = renderWith(<PostCard post={post} replies={[]} onViewer={() => {}} pictures={{ onOpen: () => {} }} />, services);
  await vi.waitFor(() => expect(container.querySelector(".post-summary img")?.getAttribute("src")).toBe("https://files.test/a.png"));
  expect(asked).toEqual(["p"]);
});

it("keeps a drawing's room in the text before the text is first painted", () => {
  const scene = { sha256: "j", name: "map.excalidraw", size: 1, type: "application/octet-stream" };
  const picture = { sha256: "p", name: "drawing-j.png", size: 1, type: "image/png", width: 308, height: 178 };
  const attachments = [scene, picture].map((file, index) => ({ index, file }));
  const summary_html = '<p><img src="cadenza-file:j" alt="Map"></p>';
  const post = { id: "p1", seq: 1, created_at: 0, title: "Trip", summary_html, attachments };
  let first: (string | null | undefined)[] = [];
  function Page() {
    const box = useRef<HTMLDivElement>(null);
    // Runs before the browser paints.
    useLayoutEffect(() => {
      const img = box.current?.querySelector(".post-summary img");
      first = [img?.getAttribute("width"), img?.getAttribute("height")];
    }, []);
    return (
      <div ref={box}>
        <PostCard post={post} replies={[]} onViewer={() => {}} pictures={{ onOpen: () => {} }} />
      </div>
    );
  }
  const { services } = makeServices({});
  services.resolveFile = () => new Promise(() => {});
  renderWith(<Page />, services);
  expect(first).toEqual(["308", "178"]);
});
