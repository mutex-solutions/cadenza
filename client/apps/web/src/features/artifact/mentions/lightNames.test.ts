import { expect, it } from "vitest";
import { mentionCases } from "@cadenza/app-state/test/mentions";
import { lightNames } from "./lightNames.ts";

it.each(mentionCases)("matches the server for $why", ({ text, handles, expected }) => {
  const root = document.createElement("div");
  const reply = document.createElement("p");
  reply.className = "post-summary";
  reply.textContent = text;
  root.append(reply);
  const people = new Map(handles.map((handle) => [handle, { role: "view", state: "in" }]));
  const stop = lightNames(root, people, () => undefined);
  const lit = [...root.querySelectorAll("button")].map((b) => b.textContent);
  stop();
  expect(lit).toEqual(expected);
});
