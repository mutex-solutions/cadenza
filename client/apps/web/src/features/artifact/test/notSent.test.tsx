// The line that says a Send may not have gone stays until the words are sent or changed, also once the server is back.
import { ApiError } from "@cadenza/app-transport";
import type { QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { questionWords } from "@cadenza/app-state";
import { key, openArtifact, question, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));
afterEach(() => void vi.useRealTimers());

const NEVER = /Nothing was sent/;
const LOST = /may have gone through/;
const never = () => new ApiError("offline", "No connection to the server. Nothing was sent.", 0, undefined, undefined, { neverSent: true });
const lost = () => new ApiError("offline", "The server didn't respond, so this may have gone through.", 0);
const errors = [
  ["nothing was sent", never, NEVER],
  ["it may have gone through", lost, LOST],
] as const;

const lines = (line: RegExp | string) => screen.queryAllByText(line).length;
const view = (q: Partial<QuestionView> = {}, extra: Partial<ThreadView> = {}) =>
  threadView("t1", { questions: [question("q_1", q)], ...extra });
const review = { review: true, choices: undefined };
const given = (extra: Partial<ReplyView> = {}): ReplyView => ({
  id: "r_1",
  kind: "answer",
  thread: "t1",
  post: "p_1",
  question: "q_1",
  text: "",
  delivered: false,
  created_at: Date.now(),
  ...extra,
});

/** The artifact on a server whose calls fail with an error. */
function open(v: ThreadView, error: () => ApiError, features: string[] = []) {
  const made = openArtifact(v, { "GET /api/v1/version": () => ({ body: { features } }) });
  const call = made.services.client.call.bind(made.services.client);
  const failed: string[] = [];
  made.services.client.call = ((name: string, ...more: never[]) => {
    if (!["answer", "add-reply", "send-answers"].includes(name)) return (call as (...a: unknown[]) => unknown)(name, ...more);
    failed.push(name);
    return Promise.reject(error());
  }) as typeof call;
  return {
    ...made,
    failed,
    arrives: async (next: ThreadView) => {
      made.update(next);
      await act(async () => void (await made.services.sync.refreshThread("t1")));
    },
  };
}

/** The server is away for so long, and answers again: the browser says so, and the tab comes back in front. */
async function backAfter(ms: number) {
  vi.useFakeTimers();
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => void (await vi.advanceTimersByTimeAsync(ms)));
  vi.restoreAllMocks();
  act(() => void window.dispatchEvent(new Event("online")));
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => void (await vi.advanceTimersByTimeAsync(0)));
  vi.useRealTimers();
}

describe.each(errors)("an answer of which the line says that %s", (_, error, line) => {
  const fails = async () => {
    const made = open(view(), error);
    fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
    fireEvent.click(screen.getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(lines(line)).toBe(1));
    return made;
  };

  it.each([1_000, 60_000])("keeps it when the server is back after %i ms, and sends nothing by itself", async (ms) => {
    const { failed } = await fails();
    await backAfter(ms);
    expect(lines(line)).toBe(1);
    expect(failed).toEqual(["answer"]);
    expect(screen.getByRole("radio", { name: /Retry once/ }).getAttribute("aria-checked")).toBe("true");
  });

  it("loses it when the words change", async () => {
    await fails();
    fireEvent.click(screen.getByRole("radio", { name: /Quarantine both/ }));
    expect(lines(line)).toBe(0);
  });

  it("shows the answer another device gave, and no line", async () => {
    const { arrives } = await fails();
    await arrives(view({ status: "answered" }, { replies: [given({ choice: "Quarantine both" })] }));
    expect(document.body.textContent).toContain("You answered Quarantine both");
    expect(lines(line)).toBe(0);
  });
});

it("choosing an answer clears a failed Skip", async () => {
  open(view(), never, ["questions"]);
  fireEvent.click(await screen.findByRole("button", { name: "Skip" }));
  await waitFor(() => expect(lines(NEVER)).toBe(1));
  fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
  expect(lines(NEVER)).toBe(0);
});

it("Send all keeps its line when the server is back, until what waits is changed", async () => {
  open(view(), lost, ["questions"]);
  fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
  fireEvent.click(await screen.findByRole("button", { name: "Send all" }));
  await waitFor(() => expect(lines(questionWords.maybeSent)).toBe(1));
  await backAfter(1_000);
  expect(lines(questionWords.maybeSent)).toBe(1);
  fireEvent.click(screen.getByRole("button", { name: "Change" }));
  fireEvent.click(await screen.findByRole("radio", { name: /Quarantine both/ }));
  fireEvent.click(screen.getByRole("button", { name: "Add to queue" }));
  await screen.findByRole("button", { name: "Send all" });
  expect(lines(questionWords.maybeSent)).toBe(0);
});

describe.each(errors)("a comment of which the line says that %s", (_, error, line) => {
  it.each([1_000, 60_000])("keeps it after %i ms until its words change", async (ms) => {
    const { failed } = open(threadView("t1"), error);
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(lines(line)).toBe(1));
    await backAfter(ms);
    expect(lines(line)).toBe(1);
    expect(failed).toEqual(["add-reply"]);
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter!" } });
    expect(lines(line)).toBe(0);
  });

  it("is the same for Approve and for what should change", async () => {
    open(view(review), error);
    fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
    await waitFor(() => expect(lines(line)).toBe(1));
    await backAfter(1_000);
    expect(lines(line)).toBe(1);
    fireEvent.click(screen.getByRole("button", { name: "Request changes" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Shorter" } });
    expect(lines(line)).toBe(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(within(dialog).queryAllByText(line)).toHaveLength(1));
    await backAfter(1_000);
    expect(within(dialog).queryAllByText(line)).toHaveLength(1);
  });
});
