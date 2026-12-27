import { expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { fakeClient, fakeSync, renderInApp } from "../../test/artifact";
import { MentionQuestions } from "./MentionQuestions";
import type { Mentions } from "./useMentions";

const asked = (id: string, handle: string, name: string) => ({
  person: { id, handle, name, server: "cz.test" },
  by_kind: "agent",
  by_id: "s1",
  place: "p1",
  excerpt: `Ask @${handle}.`,
});

it("says why a decision failed in its own question, above the buttons", async () => {
  const client = fakeClient({
    "mention-decide": () => {
      throw new ApiError("unavailable", "no room left", 503);
    },
  });
  const data = { id: "t1", client, owner: true, questions: [asked("p3", "lan", "Lan"), asked("p4", "bao", "Bao")], ask: jest.fn() };
  const mentions = { data, answered: jest.fn() } as unknown as Mentions;
  await renderInApp(<MentionQuestions mentions={mentions} />, { client, sync: fakeSync() });
  await fireEvent.press(screen.getAllByText("Allow")[0]!);
  await screen.findByText(/no room left/i);
  const lines = screen.getAllByText(/^Your agent wants|room left|^Allow$|Can view$/i).map((line) => String(line.props.children));
  expect(lines).toEqual([
    "Your agent wants to share this with @lan",
    "Lan · cz.test ·\u00a0Can\u00a0view",
    "No room left.",
    "Allow",
    "Your agent wants to share this with @bao",
    "Bao · cz.test ·\u00a0Can\u00a0view",
    "Allow",
  ]);
});
