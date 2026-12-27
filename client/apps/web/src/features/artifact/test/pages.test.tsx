import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const md = (html: string) => ({ md: "", html });

/** A version laid out in three pages, as the server sends it. */
function pagedView(posts = 1) {
  const data = {
    template: "@pages",
    version: 1,
    slots: [
      { name: "intro", block: "text", label: "Review", value: md('<p>Read the <a href="#plan/steps">plan</a>.</p>') },
      { name: "steps", block: "text", label: "Plan / Build order", heading: "Build order", value: md("<p>Set the rules</p>") },
      { name: "rules", block: "text", label: "Sharing / Link rules", heading: "Link rules", value: md("<p>A fixed link</p>") },
    ],
    pages: [
      { id: "start", title: "Review", slots: ["intro"] },
      { id: "plan", title: "Plan", slots: ["steps"] },
      { id: "sharing", title: "Sharing", slots: ["rules"] },
    ],
  };
  const post = (id: string, seq: number) => ({
    id,
    seq,
    title: `Version ${seq}`,
    created_at: Date.now() - 1000,
    attachments: [{ index: 0, template: "@pages", version: 1, data }],
  });
  const view = threadView("t1");
  return {
    ...view,
    thread: { ...view.thread, posts },
    posts: Array.from({ length: posts }, (_, i) => post(`p_${i + 1}`, i + 1)),
  };
}

const shown = () => [...document.querySelectorAll<HTMLElement>(".cz-page")].filter((p) => !p.hidden).map((p) => p.dataset.page);
const here = () => location.pathname + location.search;

afterEach(() => history.replaceState(null, "", "/"));

describe("a question about a part on another page", () => {
  const withAsks = () =>
    openArtifact({
      ...pagedView(),
      questions: [
        question("q_a", { post_id: "p_1", at: { attachment: 0, page: "start" }, text_html: "<p>Ready?</p>" }),
        question("q_b", { post_id: "p_1", at: { attachment: 0, block: "intro" } }),
        question("q_c", { post_id: "p_1", at: { attachment: 0, block: "rules" } }),
      ],
    });

  it("puts a page question under its title, before the first part", async () => {
    withAsks();
    await waitFor(() => expect(shown()).toEqual(["start"]));
    expect((await screen.findByText("Ready?")).closest(".cz-place")?.nextElementSibling?.className).toContain("cz-slot");
  });

  it("counts the page even when no question is in view", async () => {
    withAsks();
    await waitFor(() => expect(shown()).toEqual(["start"]));
    const bar = document.querySelector(".cz-qbar")!;
    expect(bar.textContent).toContain("2 questions here · 2 left");
    expect(bar.textContent).toContain("3 left overall");
    key("N");
    expect(bar.textContent).toContain("None here · 3 left overall");
    key("N");
    expect(bar.textContent).toContain("1 question here · 1 left");
  });

  it("lists the open count beside each page with questions", async () => {
    withAsks();
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("C");
    expect([...document.querySelectorAll(".cz-contents-page")].map((a) => a.textContent)).toEqual(["Review2", "Plan", "Sharing1"]);
  });

  it("opens that page when you go to the question", async () => {
    history.replaceState(null, "", "/a/t1");
    const view = pagedView();
    const ask = (n: number, block: string) =>
      question(`q_${n}`, { n, post_id: "p_1", text_html: `<p>Question ${n}?</p>`, at: { attachment: 0, block } });
    openArtifact({ ...view, questions: [ask(1, "intro"), ask(2, "rules")] });
    await waitFor(() => expect(shown()).toEqual(["start"]));
    const card = (await screen.findByText("Question 2?")).closest<HTMLElement>(".cz-place")!;
    expect(card.closest<HTMLElement>(".cz-page")?.dataset.page).toBe("sharing");
    const bar = await screen.findByRole("group", { name: "Questions" });
    const next = within(bar).getByRole("button", { name: "Next open question" });
    fireEvent.click(next);
    expect(shown()).toEqual(["start"]);
    const steps = history.length;
    fireEvent.click(next);
    expect(shown()).toEqual(["sharing"]);
    expect(document.activeElement?.closest("[data-question]")?.getAttribute("data-question")).toBe("q_2");
    // Back leaves the artifact, however many questions you went through.
    expect(history.length).toBe(steps);
    expect([...document.querySelectorAll("button")].find((b) => b.textContent === "‹ Back")?.hidden).toBe(true);
  });
});

describe("a version with pages", () => {
  it("opens on its first page, follows a link, names the page in the address and comes back with Back", async () => {
    history.replaceState(null, "", "/a/t1");
    openArtifact(pagedView());
    await waitFor(() => expect(shown()).toEqual(["start"]));
    expect(here()).toBe("/a/t1");
    fireEvent.click(screen.getByRole("link", { name: "plan" }));
    expect(shown()).toEqual(["plan"]);
    expect(here()).toBe("/a/t1?post=p_1&page=plan&part=steps");
    history.back();
    await waitFor(() => expect(shown()).toEqual(["start"]));
    expect(here()).toBe("/a/t1");
  });

  it("steps through the pages and opens Contents with the keys", async () => {
    history.replaceState(null, "", "/a/t1");
    openArtifact(pagedView());
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    expect(shown()).toEqual(["plan"]);
    expect(here()).toBe("/a/t1?post=p_1&page=plan");
    key("P");
    expect(shown()).toEqual(["start"]);
    key("C");
    expect(screen.getByRole("searchbox", { name: "Find in this version" })).toBeTruthy();
  });

  it("opens the version and page an address names, and forgets the page when another version is picked", async () => {
    history.replaceState(null, "", "/a/t1?post=p_1&page=sharing");
    openArtifact(pagedView(2));
    await waitFor(() => expect(shown()).toEqual(["sharing"]));
    expect(screen.getAllByRole("tab").find((t) => t.getAttribute("aria-selected") === "true")?.textContent).toContain("1");
    fireEvent.click(screen.getAllByRole("tab")[1]!);
    await waitFor(() => expect(shown()).toEqual(["start"]));
    expect(here()).toBe("/a/t1");
  });

  const version = () => screen.getAllByRole("tab").findIndex((t) => t.getAttribute("aria-selected") === "true") + 1;

  it("goes Back to the version an entry names, not only to its page", async () => {
    history.replaceState(null, "", "/a/t1?post=p_1");
    openArtifact(pagedView(2));
    await waitFor(() => expect(shown()).toEqual(["start"]));
    expect(version()).toBe(1);
    fireEvent.click(screen.getByRole("link", { name: "plan" }));
    fireEvent.click(screen.getAllByRole("tab")[1]!);
    await waitFor(() => expect(version()).toBe(2));
    history.back();
    await waitFor(() => expect(here()).toBe("/a/t1?post=p_1"));
    await waitFor(() => expect(version()).toBe(1));
  });

  it("names an older version in the address when its tab is picked, and keeps naming it on its first page", async () => {
    history.replaceState(null, "", "/a/t1");
    openArtifact(pagedView(2));
    await waitFor(() => expect(shown()).toEqual(["start"]));
    fireEvent.click(screen.getAllByRole("tab")[0]!);
    expect(here()).toBe("/a/t1?post=p_1");
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    key("P");
    expect(here()).toBe("/a/t1?post=p_1");
  });

  it("moves the address along when a new version takes the place of the one on screen", async () => {
    history.replaceState(null, "", "/a/t1");
    const made = openArtifact(pagedView());
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    expect(here()).toBe("/a/t1?post=p_1&page=plan");
    made.update(pagedView(2));
    await act(() => made.services.sync.refreshThread("t1"));
    await waitFor(() => expect(version()).toBe(2));
    expect(here()).toBe("/a/t1");
  });

  it("shares a private link to the page on screen, and says how many pages go for the version it freezes", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    history.replaceState(null, "", "/a/t1");
    openArtifact(pagedView(2));
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    key("S");
    const dialog = await screen.findByRole("dialog", { name: /^Share/ });
    expect(dialog.textContent).toContain("All 3 pages are shared, including collapsed parts.");
    fireEvent.click(within(dialog).getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(`${location.origin}/a/t1?post=p_2&page=plan`));
  });

  it("lets a comment name a part of the page on screen", async () => {
    history.replaceState(null, "", "/a/t1");
    const { f } = openArtifact(pagedView(), { "POST /api/v1/replies": () => ({ body: { reply: "r_5" } }) });
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    key("c");
    const dialog = screen.getByRole("dialog", { name: "Comment" });
    expect(within(dialog).queryByRole("button", { name: "Page Review" })).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "Build order, page Plan" }));
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Tests first" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/replies")[0]?.body).toEqual({
        post_id: "p_1",
        kind: "comment",
        text: "Tests first",
        spot: { attachment: 0, block: "steps" },
        send_id: expect.any(String),
      }),
    );
  });

  it("sends a comment again on its part, also from another page", async () => {
    history.replaceState(null, "", "/a/t1");
    const { f } = openArtifact(pagedView(), { "POST /api/v1/replies": () => Promise.reject(new Error("lost")) as never });
    await waitFor(() => expect(shown()).toEqual(["start"]));
    key("N");
    key("c");
    const dialog = screen.getByRole("dialog", { name: "Comment" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Build order, page Plan" }));
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Tests first" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    const bodies = () => f.of("POST", "/api/v1/replies").map((r) => r.body);
    await within(dialog).findByRole("alert");
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    key("N");
    await waitFor(() => expect(shown()).toEqual(["sharing"]));
    key("c");
    const again = within(screen.getByRole("dialog", { name: "Comment" }));
    expect(again.getByRole("button", { name: "Build order, page Plan" }).getAttribute("aria-pressed")).toBe("true");
    expect(again.getByRole("button", { name: "Link rules, page Sharing" })).toBeTruthy();
    fireEvent.click(again.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(bodies()).toHaveLength(2));
    expect(bodies()[1]).toEqual(bodies()[0]);
  });
});
