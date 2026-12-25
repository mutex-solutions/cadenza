// "Approve open proposals" in the list of questions: into the queue, with Undo, and sent only with Send all.
import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import type { QuestionView } from "@cadenza/app-transport/api";
import { unsent } from "../../../lib/unsent";
import { screenReaderProblems } from "../../../test/a11y";
import { aQuestion, aView } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";
import { settle } from "../useSettled";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: () => React.createElement(View) };
});

const ask = (id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, ...over });
const propose = (id: string, over: Partial<QuestionView> = {}) =>
  ask(id, { choices: undefined, proposal_html: `<p>Plan ${id}</p>`, ...over });
const asking = (questions: QuestionView[]) => aView({ questions });
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const said = (id: string) => unsent.read("src1", id);
const openList = () => press(screen.queryByTestId("question-waiting") ? "question-waiting" : "question-list");

const usual = settle.ms;
afterEach(() => void (settle.ms = usual));

describe("Approve open proposals", () => {
  it("puts them in the queue and sends nothing until Send all", async () => {
    settle.ms = 0;
    unsent.keep("src1", "c", { decision: "reject", queued: "1" });
    const s = await openArtifact(asking([propose("a"), propose("b"), propose("c"), ask("d", { recommend: "Blue" })]), {
      "send-answers": () => ({ replies: [{}, {}, {}], open: 1 }),
    });
    await openList();
    await fireEvent.press(screen.getByRole("button", { name: "Approve open proposals (2)" }));
    expect(screen.getByText("2 approved, not sent yet")).toBeTruthy();
    expect(screen.queryByTestId("approve-open")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    expect(said("d")).toEqual({});
    expect(s.sent("send-answers")).toEqual([]);
    await act(async () => void (await new Promise((done) => setTimeout(done, 0))));
    await press("list-send-all");
    expect(s.sent("send-answers")).toMatchObject([
      {
        body: {
          answers: [
            { question_id: "a", decision: "approve" },
            { question_id: "b", decision: "approve" },
            { question_id: "c", decision: "reject" },
          ],
        },
      },
    ]);
  });

  it("can be undone", async () => {
    await openArtifact(asking([propose("a"), propose("b")]));
    await openList();
    await press("approve-open");
    await fireEvent.press(screen.getByRole("button", { name: "Undo" }));
    expect([said("a"), said("b")]).toEqual([{}, {}]);
    expect(screen.queryByTestId("approved-line")).toBeNull();
    expect(screen.getByTestId("approve-open")).toBeTruthy();
  });

  it("holds Send all back for a moment, so a double tap sends nothing", async () => {
    settle.ms = 60_000;
    const s = await openArtifact(asking([propose("a"), propose("b")]));
    await openList();
    await press("approve-open");
    expect(screen.getByTestId("list-send-all").props.accessibilityState.disabled).toBe(true);
    await press("list-send-all");
    expect(s.sent("send-answers")).toEqual([]);
  });

  it("leaves out a proposal the agent takes back, before or after the press", async () => {
    const gone = { status: "withdrawn" } as const;
    const s = await openArtifact(asking([propose("a"), propose("b"), propose("c"), propose("d")]));
    await openList();
    await s.arrives(asking([propose("a", gone), propose("b"), propose("c"), propose("d")]));
    await fireEvent.press(screen.getByRole("button", { name: "Approve open proposals (3)" }));
    expect(said("a")).toEqual({});
    await s.arrives(asking([propose("a", gone), propose("b", gone), propose("c"), propose("d")]));
    expect(screen.getByText("2 approved, not sent yet")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Take out: b/ })).toBeNull();
  });

  // The buttons stand at the bottom of the sheet: what a second tap hits is the button as far from the bottom.
  it("a second tap right after Use recommended approves nothing", async () => {
    settle.ms = 60_000;
    const footer = () => ["use-recommended", "approve-open", "list-send-all"].filter((id) => screen.queryByTestId(id));
    await openArtifact(asking([propose("a"), propose("b"), ask("c", { recommend: "Blue" })]));
    await openList();
    const place = footer().indexOf("use-recommended") - footer().length;
    await press("use-recommended");
    expect(said("c")).toMatchObject({ choice: "Blue", queued: "1" });
    const under = footer().at(place);
    if (under) await press(under);
    expect([said("a"), said("b")]).toEqual([{}, {}]);
  });

  it("holds Send all back again when you approve once more right after Undo", async () => {
    settle.ms = 50;
    const s = await openArtifact(asking([propose("a"), propose("b")]));
    await openList();
    await press("approve-open");
    await act(async () => void (await new Promise((done) => setTimeout(done, 80))));
    settle.ms = 60_000;
    await fireEvent.press(screen.getByRole("button", { name: "Undo" }));
    await press("approve-open");
    // Not there when Approve is held back too.
    if (screen.queryByTestId("list-send-all")) await press("list-send-all");
    expect(s.sent("send-answers")).toEqual([]);
  });

  it("a second tap doesn't press Use recommended, which may come where it was", async () => {
    settle.ms = 60_000;
    unsent.keep("src1", "d", { decision: "reject", queued: "1" });
    await openArtifact(asking([propose("a"), propose("b"), ask("c", { recommend: "Blue" }), propose("d")]));
    await openList();
    await press("approve-open");
    await press("use-recommended");
    expect(said("a")).toMatchObject({ decision: "approve", queued: "1" });
    expect(said("c")).toEqual({});
  });

  it("ends Undo when the list closes, so it never takes out what you approve yourself later", async () => {
    settle.ms = 0;
    await openArtifact(asking([propose("a"), propose("b")]));
    await openList();
    await press("approve-open");
    await fireEvent.press(screen.getByRole("button", { name: /^Take out: a/ }));
    await press("sheet-close");
    await act(async () => unsent.keep("src1", "a", { decision: "approve", queued: "1" }));
    await openList();
    expect(screen.queryByTestId("approved-line")).toBeNull();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    // Closing takes nothing out of the queue.
    expect([said("a"), said("b")]).toMatchObject([
      { decision: "approve", queued: "1" },
      { decision: "approve", queued: "1" },
    ]);
  });

  it("isn't offered for one open proposal", async () => {
    await openArtifact(asking([propose("a"), propose("b", { status: "withdrawn" }), ask("c", { recommend: "Blue" })]));
    await openList();
    expect(screen.getByTestId("use-recommended")).toBeTruthy();
    expect(screen.queryByTestId("approve-open")).toBeNull();
  });

  it("isn't offered by a server without a queue", async () => {
    await openArtifact(asking([propose("a"), propose("b")]), { version: () => ({ features: [] }) });
    await openList();
    expect(screen.queryByTestId("approve-open")).toBeNull();
  });
});
