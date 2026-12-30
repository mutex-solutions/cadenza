// Undo belongs to the answer just sent, even while the server is still taking it back.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const path = "/api/v1/questions/q1/answer";
const open = () => threadView("t1", { questions: [question("q1")] });

async function answered(fail = false) {
  const back = Promise.withResolvers<void>();
  const made = openArtifact(open(), {
    [`POST ${path}`]: () => ({ body: { reply: "r1" } }),
    "POST /api/v1/replies/r1/take-back": async () => {
      await back.promise;
      if (fail) return { status: 409, body: { error: { kind: "conflict", message: "Already picked up" } } };
      made.update(open());
      return { body: {} };
    },
  });
  fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await screen.findByRole("button", { name: "Undo" });
  async function refresh(delivered: boolean) {
    const reply = {
      id: "r1",
      thread: "t1",
      post: "p_1",
      question: "q1",
      kind: "answer",
      choice: "Retry once",
      delivered,
      created_at: Date.now(),
    };
    made.update(threadView("t1", { questions: [question("q1", { status: "answered" })], replies: [reply] }));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
  }
  await refresh(false);
  await screen.findByText(/You answered/);
  return { ...made, back, refresh };
}

it.each([false, true])("keeps 1 Enter while Undo waits (refused: %s)", async (fail) => {
  const { f, back } = await answered(fail);
  if (fail) fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  else key("z", { ctrlKey: true });
  key("1");
  fireEvent.keyDown(document.activeElement!, { key: "Enter" });
  expect(f.of("POST", path)).toHaveLength(1);
  expect(document.activeElement?.getAttribute("aria-checked")).toBe("true");
  await act(async () => back.resolve());
  if (fail) {
    await screen.findByText(/Already picked up/);
    expect(screen.getByRole("radio", { name: /Retry once/ }).getAttribute("aria-checked")).toBe("true");
    expect(f.of("POST", path)).toHaveLength(1);
  } else {
    await waitFor(() => expect(f.of("POST", path)).toHaveLength(2));
    expect(f.of("POST", path)[1]?.body).toMatchObject({ choice: "Retry once" });
  }
});

it("removes Undo from the message when the agent picks the answer up", async () => {
  const { refresh, services } = await answered();
  expect(services.toaster.getState()?.undo).toBeDefined();
  await refresh(true);
  await screen.findByText(/has it/);
  expect(services.toaster.getState()?.undo).toBeUndefined();
});

it("delivery leaves the Undo of a later message alone", async () => {
  const { refresh, services } = await answered();
  const other = () => {};
  act(() => services.toaster.show("Starred", other));
  await refresh(true);
  expect(services.toaster.getState()?.undo).toBe(other);
});

it("a review's Undo ends when the verdict is picked up", async () => {
  const q = question("q1", { review: true, choices: undefined });
  const made = openArtifact(threadView("t1", { questions: [q] }), {
    [`POST ${path}`]: () => ({ body: { reply: "r1" } }),
  });
  fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
  await screen.findByRole("button", { name: "Undo" });
  const reply = {
    id: "r1",
    thread: "t1",
    post: "p_1",
    question: "q1",
    kind: "answer",
    verdict: "approve",
    delivered: true,
    created_at: Date.now(),
  };
  made.update(threadView("t1", { questions: [{ ...q, status: "answered" }], replies: [reply] }));
  await act(async () => void (await made.services.sync.refreshThread("t1")));
  await screen.findByText(/has it/);
  expect(made.services.toaster.getState()?.undo).toBeUndefined();
});
