// A question an agent asks on its own: the artifact is named after it, and its first part and its card would say it again.
import { fireEvent, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { openArtifact, question, threadView } from "./setup.tsx";
import { thread } from "../../../app/test/helpers.tsx";

const TITLE = "Use the dark theme?";
const slot = (name: string, label: string, html: string) => ({ name, block: "text", label, value: { html: `<p>${html}</p>` } });
const view = (title = TITLE) => {
  const base = threadView("t1");
  const data = {
    template: "decision",
    version: 1,
    slots: [slot("what", "Decision", TITLE), slot("why", "Why", "The screenshots come next.")],
  };
  return threadView("t1", {
    thread: thread("t1", { title }),
    posts: [{ ...base.posts[0]!, id: "p_1", title, attachments: [{ index: 0, template: "decision", data }] }],
    questions: [question("q_1", { text_html: `<p>${TITLE}</p>` })],
  });
};
/** The places on the page that show the question to somebody who sees it. */
const shown = () => screen.getAllByText(TITLE).filter((el) => !el.closest(".sr-only") && !el.closest("nav, header, [aria-label=Path]"));

it("stands on the page once, as the title; the card has it for a screen reader", async () => {
  openArtifact(view());
  expect(await screen.findByText("The screenshots come next.")).toBeTruthy();
  expect(screen.queryByText("Decision")).toBeNull();
  expect(shown().map((el) => el.tagName)).toEqual(["H1"]);
  expect(screen.getByRole("form", { name: TITLE })).toBeTruthy();
});

it("stands on its card when the artifact has another title", async () => {
  openArtifact(view("Theme"));
  expect(await screen.findByText("The screenshots come next.")).toBeTruthy();
  expect(shown()).toHaveLength(1);
  expect(shown()[0]?.closest(".cz-ask")).toBeTruthy();
});

it("doesn't come back on the card while your answer waits in the queue", async () => {
  openArtifact(view(), { "GET /api/v1/version": () => ({ body: { features: ["questions"] } }) });
  fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
  expect((await screen.findByRole("region", { name: "Waiting to be sent" })).textContent).toContain(TITLE);
  expect(shown().map((el) => el.tagName)).toEqual(["H1"]);
});
