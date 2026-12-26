import { fireEvent } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { PostCard } from "./PostCard.tsx";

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
