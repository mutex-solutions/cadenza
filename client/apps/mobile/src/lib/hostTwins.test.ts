// @vitest-environment happy-dom
import { expect, it } from "vitest";
import type { PostView } from "@cadenza/app-transport/api";
import { withPictures } from "./drawingPictures";
import { buildHostHtml } from "./hostHtml";
import { hostPosts } from "./hostPosts";

const scene = (name: string, sha256: string) => ({ name, sha256, size: 1, type: "application/octet-stream" });
const picture = (of: string) => ({ name: `drawing-${of}.webp`, sha256: `picture-${of}`, size: 1, type: "image/webp" });
const post = (seq: number, summary_html: string, files: ReturnType<typeof scene>[]): PostView => ({
  id: `p${seq}`,
  seq,
  title: "Trip",
  created_at: 1,
  summary_html,
  attachments: files.map((file, index) => ({ index, file })),
});
const text = (...of: string[]) => of.map((sha) => `<p><img src="cadenza-file:${sha}" alt="Map"></p>`).join("");

/** The pictures the page asks for in the text, and the names of the files under it. */
function drawn(posts: object[]) {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<div id="posts"></div>';
  let below: string[] = [];
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: () => undefined };
  w.CadenzaViewer = {
    renderPost: (_: unknown, attachments: { file: { name: string } }[]) => {
      below = attachments.map((a) => a.file.name);
      return { destroy: () => undefined };
    },
    setLazyLoaders: () => undefined,
  };
  new Function(script)();
  (w.__cz as { render: (posts: object[]) => void }).render(posts);
  return { pictures: [...document.querySelectorAll<HTMLElement>(".cz-host-summary img")].map((i) => i.dataset.file), below };
}

it("shows the same drawing twice in the text, and neither once more under it", () => {
  const twins = post(1, text("old", "old"), [scene("map.excalidraw", "old"), picture("old"), scene("copy.excalidraw", "old")]);
  expect(drawn(hostPosts(twins, "canvas", true))).toEqual({ pictures: ["picture-old", "picture-old"], below: [] });
});

it("shows a drawing whose picture only an earlier version has", () => {
  const before = post(1, text("old", "old"), [scene("map.excalidraw", "old"), picture("old"), scene("copy.excalidraw", "old")]);
  const now = post(2, text("old", "new"), [scene("map.excalidraw", "old"), picture("new"), scene("copy.excalidraw", "new")]);
  expect(drawn(hostPosts(withPictures(now, [before, now]), "canvas", true))).toEqual({
    pictures: ["picture-old", "picture-new"],
    below: [],
  });
  expect(now.attachments).toHaveLength(3);
});
