// The same page and services can outlive the person who signed in.
import { agentPublishing, agentsPublished } from "@cadenza/app-state";
import { expect, it } from "vitest";
import { forgetAccount } from "./forgetAccount.ts";
import { keptSaves } from "./kept.ts";
import { notesStartPref } from "./notePrefs.ts";
import { makeServices } from "./test/helpers.tsx";

it("drops held and waiting messages, file links and publishing choices between accounts", async () => {
  let calls = 0;
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { features: ["agent-publishing"] } }),
    "GET /api/v1/agent-publishing": () => ({ body: { on: true } }),
    "GET /api/v1/files/abc": () => ({ body: { url: `https://files.test/${++calls}`, expires: Date.now() + 60_000 } }),
  });
  const { client, toaster } = services;
  toaster.show("Removed", () => undefined);
  toaster.hold(true);
  toaster.news("Waiting");
  const first = await services.resolveFile("abc");
  await agentPublishing(client);
  expect(agentsPublished(client)).toBe(true);
  await forgetAccount(services);
  expect.soft(toaster.getState()).toBeNull();
  expect.soft(await services.resolveFile("abc")).not.toBe(first);
  expect(agentsPublished(client)).toBe(false);
});

it("drops how much room the keys in use had in the library", async () => {
  localStorage.setItem("cadenza.keys-room", "180");
  localStorage.setItem("cadenza.notes.told", "[]");
  await forgetAccount(makeServices({}).services);
  expect(localStorage.getItem("cadenza.keys-room")).toBeNull();
  expect(localStorage.getItem("cadenza.notes.told")).toBeNull();
});

it("ignores a publishing choice that arrives after the account was forgotten", async () => {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => (release = resolve));
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { features: ["agent-publishing"] } }),
    "GET /api/v1/agent-publishing": async () => {
      await wait;
      return { body: { on: true } };
    },
  });
  const pending = agentPublishing(services.client);
  await forgetAccount(services);
  release();
  await pending;
  expect(agentsPublished(services.client)).toBe(false);
});

it("starts the next person's notes as Only you, whatever the last one chose", async () => {
  notesStartPref.set("level");
  await forgetAccount(makeServices({}).services);
  expect(notesStartPref.get()).toBe("owner");
});

it("forgets which drafts the last person saved here", async () => {
  keptSaves.write('{"d1":1}');
  await forgetAccount(makeServices({}).services);
  expect(keptSaves.read()).toBeNull();
});
