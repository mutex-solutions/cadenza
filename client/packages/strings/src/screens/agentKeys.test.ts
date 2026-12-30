import { expect, it } from "vitest";
import * as shared from "../index.ts";
import { agentKeys, giveText } from "./agentKeys.ts";

it("keeps the words about keys for agents out of what every app loads", () => {
  expect(JSON.stringify(shared.S)).not.toContain(agentKeys.title);
  expect(Object.keys(shared)).not.toContain("agentKeys");
});

it("names the end on a timed button and leaves once alone", () => {
  const command = { method: "env", submit: "" };
  expect(giveText(command, 0, false, "")).toBe("Give once");
  expect(giveText(command, 900, false, "Thu 14:15")).toBe("Give until Thu 14:15");
  expect(giveText({ method: "fill", submit: "yes" }, 900, false, "2:15 PM")).toBe("Fill in and submit until 2:15 PM");
});
