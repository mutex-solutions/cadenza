import { expect, it } from "vitest";
import { drawnCases, drawnMentions } from "@cadenza/app-state/test/mentions";
import { lightNames } from "./lightNames.ts";

it.each(drawnCases)("matches the server for $why", ({ text, handles, expected }) => {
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

it.each(drawnMentions)("lights a name only where the word ends: $html", ({ html, lit }) => {
  const root = document.createElement("div");
  root.innerHTML = `<div class="post-summary"><p>${html}</p><p>i</p></div>`;
  const people = new Map(["ma", "mai", "lan", "tam", "hoa", "bao", "anh", "thu"].map((handle) => [handle, { role: "view", state: "in" }]));
  const stop = lightNames(root, people, () => undefined);
  const names = [...root.querySelectorAll("button")].map((b) => b.textContent);
  stop();
  expect(names).toEqual(lit);
});
