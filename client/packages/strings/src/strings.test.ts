import { describe, expect, it } from "vitest";
import { S } from "./index.ts";
import { noteEditor } from "./screens/noteEditor.ts";

type Tree = { [k: string]: string | ((...a: never[]) => string) | Tree };

function leaves(t: Tree, path = ""): [string, string][] {
  return Object.entries(t).flatMap(([k, v]) => {
    const p = path ? `${path}.${k}` : k;
    if (typeof v === "string") return [[p, v] as [string, string]];
    if (typeof v === "function") return [];
    return leaves(v, p);
  });
}

describe("strings", () => {
  it("are sentence case and never empty", () => {
    for (const [key, text] of leaves({ ...S, noteEditor } as unknown as Tree)) {
      expect(text.trim(), key).not.toBe("");
      expect(text[0], key).toBe(text[0]!.toUpperCase());
    }
  });

  it("fill in their parts", () => {
    expect(S.member.notSavedRow("Trip")).toBe("Trip, not saved");
    expect(S.app.notFound("/x")).toBe("There's no page at /x.");
    expect(S.sources.removeQuestion("Home")).toBe("Remove Home from this phone?");
    expect(S.sources.removeNote("Home")).toBe("Nothing on Home changes.");
    expect(S.sources.removeNote("Home", "cz.local")).toBe("Home is cz.local. Nothing on it changes.");
    expect(S.sources.removeNote("cz.local", "cz.local")).toBe("Nothing on cz.local changes.");
    expect(S.settings.removeDeviceQuestion("Pixel 9")).toBe("Remove Pixel 9?");
    expect(S.settings.callsItself("Your iPhone")).toBe("It calls itself “Your iPhone”.");
    expect(S.onboarding.signedInAs("ana@example.com")).toBe("You're signed in as ana@example.com.");
  });

  it("says the same about a new email address on web and phone", () => {
    const t = S.accountEmail;
    expect(t.waiting("new@acme.dev")).toBe("Waiting for you to verify new@acme.dev");
    expect(t.waitingNote("old@acme.dev")).toBe("Check your inbox for the link. Until then, use old@acme.dev.");
    expect(t.waitingNote("")).toBe("Check your inbox for the link.");
    expect(t.sent("new@acme.dev")).toBe("Verification email sent to new@acme.dev. Open the link in it to finish.");
    expect(t.resent("new@acme.dev")).toBe("Verification email sent to new@acme.dev");
    expect(t.cancelled("old@acme.dev")).toBe("Change cancelled. Your email stays old@acme.dev.");
  });

  it("puts nothing before a line about agents that is a sentence", () => {
    for (const line of ["Agents see the title", "All my agents", "Hidden from agents"])
      expect(S.member.readBy(line, true) + S.member.readBy(line, false)).toBe("");
    expect(S.member.readBy("Only you", true)).toBe("Agents: ");
  });

  it("says Only you of the agents alone once people are in", () => {
    expect(S.member.withPeople("Only you", 1)).toBe("Only you");
    expect(S.member.withPeople("Only you")).toBe("Only you");
    expect(S.member.withPeople("Only you", 4)).toBe("Agents: Only you · Shared with 3");
    expect(S.member.withPeople("Only you", 1, 1)).toBe("Only you · 1 invited");
    expect(S.member.withPeople("Agents see the title", 3, 2)).toBe("Agents see the title · Shared with 2 · 2 invited");
    expect(S.member.withPeople("Codex can edit", 2)).toBe("Codex can edit · Shared with 1");
  });

  it("keeps one vocabulary for signing in, sharing links and asking for changes", () => {
    expect(S.account.signIn).toBe("Sign in");
    expect(S.menu.copyLink).toBe("Copy link");
    expect(S.menu.copyLinkHint).toBe("For people who already have access");
    expect(S.artifact.askForChanges).toBe("Request changes");
    expect(S.artifact.askedForChanges).toBe("Changes requested");
    expect(S.notifications.pushUnavailableIos).not.toMatch(/docs\//);
    expect(S.notifications.pushUnavailableAndroid).not.toMatch(/docs\//);
  });
});
