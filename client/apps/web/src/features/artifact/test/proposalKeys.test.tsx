// A proposal letter picks the same radio as its number.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { key, openArtifact, question, threadView } from "./setup.tsx";

it.each(["a", "c", "n"])("Enter sends the proposal decision picked with %s", async (letter) => {
  const q = question("q1", { choices: undefined, proposal_html: "<p>Ship now</p>" });
  const path = "/api/v1/questions/q1/answer";
  const { f } = openArtifact(threadView("t1", { questions: [q] }), {
    [`POST ${path}`]: () => ({ body: { reply: "r1" } }),
  });
  await screen.findByRole("radio", { name: /Approve/ });
  if (letter === "c") {
    key("c");
    fireEvent.change(screen.getAllByRole("textbox")[0]!, { target: { value: "Ship tomorrow" } });
  }
  key(letter);
  expect(document.activeElement?.getAttribute("aria-keyshortcuts")).toBe(letter);
  fireEvent.keyDown(document.activeElement!, { key: "Enter" });
  await waitFor(() => expect(f.of("POST", path)).toHaveLength(1));
});
