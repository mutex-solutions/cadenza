import { describe, expect, it } from "vitest";
import type { PublishRequest, SentCopy, SharedItem } from "@cadenza/app-transport/api";
import {
  behindLabel,
  connectionLine,
  copyStateLabel,
  copyWhere,
  looksLikeWarning,
  personLabel,
  publishAnswerLine,
  publishRequestLine,
  removeCopyAsk,
  removeHostAsk,
  receivedLine,
  sharedLine,
  receivedTitle,
  undoneLateLine,
} from "./wording.ts";

const sent = (x: Partial<SentCopy> = {}): SentCopy => ({
  id: "sc",
  artifact_id: "t",
  title: "Plan",
  audience: "person",
  version: 1,
  behind: 0,
  sync: "manual",
  state: "sent",
  created_at: 0,
  updated_at: 0,
  ...x,
});
const item = (x: Partial<SharedItem> = {}): SharedItem => ({
  id: "c",
  from: { id: "o", handle: "mai", name: "Mai", server: "x" },
  state: "request",
  kind: "post",
  created_at: 0,
  updated_at: 0,
  ...x,
});

describe("sent copies", () => {
  it("never say declined or blocked", () => {
    expect(copyStateLabel(sent({ state: "opened" }))).toBe("Opened");
    expect(copyStateLabel(sent({ state: "declined" }))).toBe("Sent");
    expect(copyStateLabel(sent({ state: "invited" }))).toBe("Invited");
  });
  it("wait for someone who hasn't accepted you yet", () => {
    expect(copyStateLabel(sent({ state: "pending", to: "bob@acme.dev" }))).toBe("Invited");
    expect(copyStateLabel(sent({ state: "pending" }))).toBe("Invited");
  });
  it("say how far behind they are", () => {
    expect(behindLabel(sent())).toBe("");
    expect(behindLabel(sent({ behind: 1 }))).toBe("1 version behind");
    expect(behindLabel(sent({ behind: 3 }))).toBe("3 versions behind");
    expect(behindLabel(sent({ behind: 3, state: "removed" }))).toBe("");
  });
  it("say where they went", () => {
    const link = sent({ audience: "link", host: "Mutex" });
    expect.soft(copyWhere(link)).toBe("Copy link via Mutex");
    expect(removeCopyAsk(link, "Mutex")).toContain("The link stops working and everyone loses access.");
    expect(copyWhere(sent({ audience: "public", host: "Mutex" }))).toBe("Published on Mutex");
    expect(copyWhere(sent({ to: "@bao" }))).toBe("@bao");
    expect(copyWhere(sent({ to: "@bao", host: "Mutex" }))).toBe("@bao via Mutex");
  });
  it("say where they went that their source never confirmed them", () => {
    expect(copyWhere(sent({ audience: "public", host: "Mutex", state: "unconfirmed" }))).toBe("Published on Mutex · not confirmed");
    expect(copyWhere(sent({ to: "@bao", host: "Mutex", state: "unconfirmed" }))).toBe("@bao via Mutex · not confirmed");
  });
});

describe("people and requests", () => {
  it("name a person and flag look-alikes", () => {
    expect(personLabel({ id: "o", handle: "bao", name: "", server: "x" })).toBe("@bao");
    expect(looksLikeWarning({ id: "o", handle: "rnai", name: "", server: "x", looks_like: "mai" })).toContain("@mai");
    expect(looksLikeWarning({ id: "o", handle: "bao", name: "", server: "x" })).toBe("");
  });
  it("hide a request's title until asked", () => {
    expect(sharedLine(item())).toBe("Mai wants to share an artifact");
    expect(sharedLine(item(), "Plan")).toBe("Mai wants to share “Plan”");
  });
  it("say who gave it, which version it is, and that a page is public", () => {
    expect(receivedLine(item().from, 2)).toBe("From Mai · version 2");
    expect(receivedLine(item().from)).toBe("From Mai");
    expect(receivedLine(item().from, 3, "copy")).toBe("From Mai · version 3");
    expect(receivedLine(item().from, 3, "page")).toBe("From Mai · public page · version 3");
  });
  it("tell a copy from a public page in a request, with and without the title, when the server says which it is", () => {
    const lines = (what: string) => [sharedLine(item({ what })), sharedLine(item({ what }), "Plan")];
    expect(lines("copy")).toEqual(["Mai sent you a copy", "Mai sent you a copy of “Plan”"]);
    expect(lines("page")).toEqual(["Mai sent you a public page", "Mai sent you the public page “Plan”"]);
  });
  it("call a page that is closed so, not Untitled", () => {
    expect(receivedTitle(item({ what: "page" }))).toBe("Public page closed");
    expect(receivedTitle(item({ what: "page", link: "https://c.test/p/x" }))).toBe("Untitled");
    expect(receivedTitle(item({ what: "copy" }))).toBe("Untitled");
    expect(receivedTitle(item({ what: "page", title: "Plan" }))).toBe("Plan");
  });
  it("say that a page somebody told you about doesn't open now", () => {
    expect(receivedLine(item().from, undefined, "page")).toBe("From Mai · public page · not open now");
  });
  it("say when Undo came so late that the agent may have heard the no", () => {
    const r = { agent: "codex" } as PublishRequest;
    expect(undoneLateLine(r, 1000, 10_999)).toBeUndefined();
    expect(undoneLateLine(r, 1000, 11_000)).toBe("It waits for you again. Codex may have heard no already, so tell it to ask again");
  });
  it("word an agent's request", () => {
    const r: PublishRequest = {
      id: "r",
      artifact_id: "t",
      session_id: "s",
      machine_id: "m",
      agent: "Codex",
      dest: "host",
      host: "Mutex",
      status: "open",
      created_at: 0,
    };
    expect(publishRequestLine({ ...r, title: "Plan" })).toBe("Codex asks to publish “Plan” to Mutex");
    expect(publishRequestLine({ ...r, title: "Plan", dest: "person", to: "@bao" })).toBe("Codex asks to send a copy of “Plan” to @bao");
    expect(publishRequestLine({ ...r, agent: "gemini" })).toBe("Gemini asks to publish an artifact to Mutex");
    expect(publishRequestLine(r)).toBe("Codex asks to publish an artifact to Mutex");
    expect(publishAnswerLine(r, "allow")).toBe("Published on Mutex");
    expect(publishAnswerLine({ ...r, dest: "person", to: "@bao" }, "allow")).toBe("Sent to @bao in your name");
    expect(publishAnswerLine(r, "deny")).toBe("Not published.");
    expect(publishAnswerLine({ ...r, dest: "person", to: "@bao" }, "deny")).toBe("Not sent.");
  });
});

it("names the source that gets permission to publish and send", () => {
  expect(connectionLine("Home")).toBe("Home can publish public pages and send copies to people under your name.");
});

describe("removeHostAsk", () => {
  it("says the copies already there stay", () => {
    expect(removeHostAsk("Acme", 0, "Home")).toEqual({ title: "Remove Acme?", message: "Home stops publishing there." });
    expect(removeHostAsk("Acme", 1, "Home").message).toBe(
      "Home stops publishing there. The copy already on Acme stays until you remove it there.",
    );
    expect(removeHostAsk("Acme", 3, "Home").message).toBe(
      "Home stops publishing there. The 3 copies already on Acme stay until you remove them there.",
    );
  });
});

describe("removing one copy", () => {
  it("says what happens to a public page and to a copy sent to a person", () => {
    expect(removeCopyAsk(sent({ audience: "public" }), "Mutex")).toMatch(/^Unpublish “Plan” from Mutex\? The link stops working\./);
    expect(removeCopyAsk(sent({ to: "@bao" }), "Mutex")).toBe("Take “Plan” back from @bao? They may have seen it.");
  });
});

describe("a share request", () => {
  it("names the kind of thing with the right article", () => {
    expect(sharedLine(item({ kind: "canvas" }))).toBe("Mai wants to share a note");
    expect(sharedLine(item({ kind: "upload" }))).toBe("Mai wants to share an upload");
  });
});

it("names a person without a name by their server, never as a bare @", () => {
  const nobody = { id: "o_1", handle: "", name: "", server: "notes.example.org" };
  expect(personLabel(nobody)).toBe("Someone on notes.example.org");
  expect(personLabel({ ...nobody, handle: "mai" })).toBe("@mai");
});
