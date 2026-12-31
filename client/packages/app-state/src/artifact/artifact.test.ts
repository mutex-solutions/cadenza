import { describe, expect, it } from "vitest";
import { titleFits } from "@cadenza/app-transport";
import type { AccessRequest, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { decisionMessage, expiresIn, grantLabel, openRequestsFor, ruleLabel, type Names } from "./access.ts";
import { answerSummary, artifactCards } from "./cards.ts";
import { agoText } from "../format.ts";
import { artifactCrumbs, artifactMeta, isOwnArtifact } from "./heading.ts";
import { prefixLine, wrapSelection } from "./markdown-edit.ts";
import secretNames from "../../../../../internal/media/testdata/secretnames.json";
import { cadenzaFile, fileKind, looksSecret, uploadProblem, uploadTitle } from "./uploads.ts";

const q = (id: string, extra: Partial<QuestionView> = {}): QuestionView => ({
  id,
  post_id: "p2",
  text_html: "<p>?</p>",
  waiting: false,
  status: "open",
  created_at: 10,
  ...extra,
});
const reply = (id: string, question: string, extra: Partial<ReplyView> = {}): ReplyView => ({
  id,
  kind: "answer",
  thread: "t1",
  question,
  delivered: false,
  created_at: 20,
  ...extra,
});
const post = (id: string, seq: number) => ({ id, seq, title: "", attachments: [], created_at: seq });
const view = (questions: QuestionView[], replies: ReplyView[] = []): ThreadView => ({
  thread: {
    id: "t1",
    title: "T",
    status: "active",
    machine: "vm0",
    agent: "codex",
    posts: 2,
    open_questions: 0,
    updated_at: 0,
    kind: "post",
  },
  posts: [post("p1", 1), post("p2", 2)],
  questions,
  replies,
});

describe("artifactCards", () => {
  it("puts the newest open review apart and the waiting questions first", () => {
    const c = artifactCards(
      view([
        q("a", { created_at: 1 }),
        q("b", { waiting: true, created_at: 5 }),
        q("r1", { review: true, created_at: 1 }),
        q("r2", { review: true, created_at: 9 }),
      ]),
    );
    expect(c.reviews.map((x) => x.id)).toEqual(["r2", "r1"]);
    expect(c.questions.map((x) => x.id)).toEqual(["b", "a"]);
  });

  it("shows each answer only on the version it was given on", () => {
    const v = view(
      [
        q("old", { status: "answered", post_id: "p1" }),
        q("oldPending", { status: "answered", post_id: "p1" }),
        q("new", { status: "answered", post_id: "p2" }),
        q("gone", { status: "dismissed" }),
      ],
      [
        reply("r1", "old", { delivered: true }),
        reply("r2", "oldPending", { created_at: 30 }),
        reply("r3", "new", { delivered: true, created_at: 25 }),
      ],
    );
    const latest = artifactCards(v);
    expect(latest.answered.map((a) => [a.question.id, a.canTakeBack])).toEqual([["new", false]]);
    expect(latest.reviews).toEqual([]);
    const first = artifactCards(v, "p1");
    expect(first.answered.map((a) => a.question.id).sort()).toEqual(["old", "oldPending"]);
    expect(first.answered.find((a) => a.question.id === "oldPending")?.canTakeBack).toBe(true);
  });
});

describe("answerSummary", () => {
  it("says what you sent", () => {
    expect(answerSummary(reply("r", "q", { verdict: "approve" }))).toBe("You approved");
    expect(answerSummary(reply("r", "q", { verdict: "request_changes", text: "fix A" }))).toBe("You requested changes · “fix A”");
    expect(answerSummary(reply("r", "q", { verdict: "request_changes" }))).toBe("You requested changes");
    expect(answerSummary(reply("r", "q", { choice: "Retry", text: "once" }))).toBe("You answered Retry · “once”");
    expect(answerSummary(reply("r", "q", {}))).toBe("You answered with files");
    const files = [{ name: "shelf.webp", sha256: "s", size: 1, type: "image/webp" }];
    expect(answerSummary(reply("r", "q", { text: "this one", files }))).toBe("You answered · “this one” · with shelf.webp");
    expect(answerSummary(reply("r", "q", { choice: "Retry", files: [...files, { ...files[0]!, name: "b.pdf" }] }))).toBe(
      "You answered Retry · with shelf.webp, b.pdf",
    );
  });
});

const names: Names = {
  machines: [{ id: "m_1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 1 }],
  sessions: [{ id: "s_3f2abc", machine_id: "m_1", machine: "vm0", agent: "claude-code", created_at: 0, last_used_at: 0 }],
};

describe("access words", () => {
  it("distinguishes a listed title from a hidden note", () => {
    const listed = { rule: "follow", hidden: false };
    expect(ruleLabel(listed, 2, names, true)).toBe("Agents see the title");
    expect(ruleLabel({ ...listed, hidden: true }, 4, names, true)).toBe("Only you");
    expect(ruleLabel({ ...listed, rule: "owner" }, 4, names, true)).toBe("Agents see the title");
  });
  it("says that the others see the title of what an agent made and only you read", () => {
    expect(ruleLabel({ rule: "owner", hidden: false }, 2, names)).toBe("Agents see the title");
    expect(ruleLabel({ rule: "owner", hidden: true }, 2, names)).toBe("Only you");
    expect(ruleLabel({ rule: "follow", hidden: true }, 4, names)).toBe("Only you");
  });
  it("says no agent sees an unpublished artifact, whatever its rule allows", () => {
    for (const rule of ["follow", "owner", "agents"])
      expect(ruleLabel({ rule, hidden: false, unpublished: true }, 4, names, true)).toBe("Hidden from agents");
  });
  it("names the rule", () => {
    expect(ruleLabel({ rule: "follow" }, 2, names)).toBe("Same computer (your default)");
    expect(ruleLabel({ rule: "owner" }, 2, names)).toBe("Only you");
    expect(ruleLabel({ rule: "machine", machine_id: "m_1" }, 2, names)).toBe("Agents on vm0");
    expect(ruleLabel({ rule: "machine", machine_id: "m_x" }, 2, names)).toBe("Agents on m_x");
    expect(ruleLabel({ rule: "agents" }, 2, names)).toBe("All my agents");
  });
  it("says of your own upload or canvas what its library row says", () => {
    expect(ruleLabel({ rule: "follow" }, 2, names, true)).toBe("Only you");
    expect(ruleLabel({ rule: "follow" }, 3, names, true)).toBe("Only you");
    expect(ruleLabel({ rule: "follow" }, 4, names, true)).toBe("All my agents");
    expect(ruleLabel({ rule: "machine", machine_id: "m_1" }, 2, names, true)).toBe("Agents on vm0");
  });

  it("counts the permissions you gave", () => {
    const g = (id: string, scope: string, subject_id: string) => ({
      id,
      artifact_id: "t1",
      scope,
      subject_id,
      origin: "request",
      created_at: 1,
      can_edit: false,
    });
    const vm0 = g("g1", "machine", "m_1");
    const session = g("g2", "session", "s_3f2abc");
    expect(ruleLabel({ rule: "owner", grants: [] }, 2, names, true)).toBe("Only you");
    expect(ruleLabel({ rule: "owner", grants: [vm0] }, 2, names, true)).toBe("Agents on vm0");
    expect(ruleLabel({ rule: "follow", grants: [session, vm0] }, 2, names, true)).toBe("Claude Code · 3f2a + 1 more");
    expect(ruleLabel({ rule: "machine", machine_id: "m_1", grants: [session] }, 2, names)).toBe("Agents on vm0 + 1 more");
    expect(ruleLabel({ rule: "follow", grants: [session] }, 2, names)).toBe("Same computer (your default) + 1 more");
    expect(ruleLabel({ rule: "agents", grants: [vm0] }, 2, names)).toBe("All my agents");
  });

  it("names grants", () => {
    expect(grantLabel({ scope: "machine", subject_id: "m_1" }, names)).toBe("Agents on vm0");
    expect(grantLabel({ scope: "session", subject_id: "s_3f2abc" }, names)).toBe("Claude Code · 3f2a");
    expect(grantLabel({ scope: "session", subject_id: "s_zzzz99" }, names)).toBe("Session zzzz");
  });

  const req = (id: string, extra: Partial<AccessRequest> = {}): AccessRequest => ({
    id,
    artifact_id: "t1",
    session_id: "s_3f2abc",
    wants: "read",
    machine_id: "m_1",
    status: "open",
    created_at: 5,
    expires_at: 1000,
    ...extra,
  });

  it("keeps open, unexpired requests for this artifact, oldest first", () => {
    const got = openRequestsFor(
      [
        req("b", { created_at: 9 }),
        req("a"),
        req("x", { artifact_id: "t2" }),
        req("d", { status: "denied" }),
        req("e", { expires_at: 50 }),
      ],
      "t1",
      100,
    );
    expect(got.map((r) => r.id)).toEqual(["a", "b"]);
  });

  it("says when a request expires", () => {
    expect(expiresIn(60 * 60_000 * 23, 0)).toBe("expires in 23 h");
    expect(expiresIn(12 * 60_000, 0)).toBe("expires in 12 min");
    expect(expiresIn(0, 10)).toBe("expires in 1 min");
  });

  it("says what a decision did", () => {
    const r = req("a");
    expect(decisionMessage("allow", r, names)).toBe("Agents on vm0 can read it");
    expect(decisionMessage("allow-session", r, names)).toBe("Claude Code · 3f2a can read it");
    expect(decisionMessage("deny", r, names)).toBe("Said no to Claude Code · 3f2a");
    expect(decisionMessage("deny-mute-session", r, names)).toBe("Said no, and muted Claude Code · 3f2a");
    expect(decisionMessage("deny-mute-machine", r, names)).toBe("Said no, and muted vm0");
  });
});

describe("heading", () => {
  const t = { title: "Nightly", machine: "vm0", agent: "claude-code", updated_at: 0, posts: 3 };
  it("tells your own artifacts apart", () => {
    expect(isOwnArtifact({ kind: "canvas" })).toBe(true);
    expect(isOwnArtifact({ kind: "upload" })).toBe(true);
    expect(isOwnArtifact({ kind: "post" })).toBe(false);
    expect(isOwnArtifact({})).toBe(false);
  });
  it("puts a page you made from a template under Yours, and an agent's under its agent", () => {
    expect(artifactCrumbs({ ...t, kind: "page", machine: "", agent: "" }).map((c) => c.label)).toEqual(["Yours", "Nightly"]);
    expect(artifactCrumbs({ ...t, kind: "page" }).map((c) => c.label)).toEqual(["vm0", "Claude Code", "Nightly"]);
  });
  it("builds the path", () => {
    expect(artifactCrumbs(t)).toEqual([{ label: "vm0" }, { label: "Claude Code" }, { label: "Nightly", current: true }]);
    expect(artifactCrumbs({ ...t, kind: "canvas" })).toEqual([{ label: "Yours" }, { label: "Nightly", current: true }]);
    const work = { id: "work.example", name: "Work" };
    const from = { label: "Work", source: "work.example" };
    expect(artifactCrumbs(t, undefined, work)).toEqual([from, ...artifactCrumbs(t)]);
    expect(artifactCrumbs({ ...t, kind: "canvas" }, undefined, work)[0]).toEqual(from);
  });
  it("names the repo of the session when the library knows it", () => {
    expect(artifactCrumbs(t, { id: "s1", repo: "https://github.com/acme/shop-web.git" })).toEqual([
      { label: "vm0" },
      { label: "shop-web", session: "s1" },
      { label: "Nightly", current: true },
    ]);
  });
  it("says when as a phrase", () => {
    expect(agoText(0, 1000)).toBe("just now");
    expect(agoText(0, 4 * 60_000)).toBe("4 min ago");
  });
  it("writes the meta line", () => {
    expect(artifactMeta({ ...t, kind: "canvas" }, 5 * 60_000)).toBe("Note · edited 5 min ago");
    expect(artifactMeta({ ...t, kind: "upload" }, 1000)).toBe("Upload · just now");
    expect(artifactMeta({ ...t, kind: "upload", files: { count: 1, ext: "docx", size: 2048 } }, 1000)).toBe(
      "DOCX · 2.0 KB · uploaded just now",
    );
    expect(artifactMeta(t, 3 * 3600_000)).toBe("3 h ago");
    expect(artifactMeta({ ...t, posts: 1, updated_at: new Date(1970, 0, 5).getTime() }, 30 * 86400_000)).toBe("1970-01-05");
    expect(artifactMeta({ ...t, template: "ui-change" }, 3 * 3600_000)).toBe("Before & after · 3 h ago");
  });
  it("follows the version shown in the meta line", () => {
    expect(artifactMeta({ ...t, template: "ui-change" }, 3 * 3600_000, 1)).toBe("Before & after · version 1 of 3 · 3 h ago");
    expect(artifactMeta(t, 3 * 3600_000, 2)).toBe("version 2 of 3 · 3 h ago");
    expect(artifactMeta(t, 3 * 3600_000, 3)).toBe("3 h ago");
    expect(artifactMeta({ ...t, kind: "canvas" }, 5 * 60_000, 1)).toBe("Note · version 1 of 3 · edited 5 min ago");
  });
});

describe("uploads", () => {
  it("distinguishes a cancelled picker from an invalid selection and finds the first .cadenza file", () => {
    expect(cadenzaFile([])).toBeUndefined();
    const text = { name: "a.cadenza.txt" };
    const valid = { name: "plan.CADENZA" };
    expect(() => cadenzaFile([text])).toThrow("Choose a .cadenza file.");
    expect(cadenzaFile([text, valid])).toBe(valid);
  });
  it("refuses the same secret file names as the server", () => {
    // The names the server's own test checks (internal/media/secretname_test.go).
    const { secret, plain } = secretNames;
    expect(secret.length).toBeGreaterThan(40);
    expect(plain.length).toBeGreaterThan(20);
    expect(secret.filter((n) => !looksSecret(n))).toEqual([]);
    expect(plain.filter((n) => looksSecret(n))).toEqual([]);
  });
  it("explains why a file can't go", () => {
    expect(uploadProblem({ name: ".env", size: 10, type: "text/plain" })).toMatch(/secret/);
    expect(uploadProblem({ name: "prod.env", size: 10, type: "text/plain" })).toBe("Looks like a secret (prod.env). Not uploaded.");
    expect(uploadProblem({ name: "a.pdf", size: 26 << 20, type: "application/pdf" })).toMatch(/Over 25 MB/);
    expect(uploadProblem({ name: "a.mp4", size: 26 << 20, type: "video/mp4" })).toBeNull();
    expect(uploadProblem({ name: "a.txt", size: 0, type: "text/plain" })).toMatch(/empty/);
  });
  it("names an upload of several files", () => {
    expect(uploadTitle(["Ke\u0302\u0301.pdf"])).toBe("Kế.pdf");
    expect(uploadTitle(["a.pdf"])).toBe("a.pdf");
    expect(uploadTitle(["a.pdf", "b.png", "c.png"])).toBe("a.pdf and 2 more");
    expect(uploadTitle([])).toBe("Upload");
  });
  it("cuts a title that is too long, keeping its ending and whole letters", () => {
    expect(uploadTitle([`${"a".repeat(196)}.txt`])).toBe(`${"a".repeat(196)}.txt`);
    expect(uploadTitle([`${"a".repeat(200)}.txt`])).toBe(`${"a".repeat(196)}.txt`);
    expect(uploadTitle([`${"a".repeat(300)}.jpg`])).toBe("a".repeat(200));
    expect(uploadTitle(["b".repeat(300)])).toBe("b".repeat(200));
    expect(uploadTitle([`${"a".repeat(200)}.txt`, "b", "c"])).toBe(`${"a".repeat(185)}.txt and 2 more`);
    const family = "👨\u200d👩\u200d👧\u200d👦";
    for (const one of ["e\u0323\u0302", "x\u0301", family]) {
      const title = uploadTitle([`${one.repeat(250)}.txt`]);
      expect(title.endsWith(".txt")).toBe(true);
      expect(title.slice(0, -4).replaceAll(one.normalize(), "")).toBe("");
      expect(titleFits(title, 200)).toBe(true);
    }
  });
  it("titles a picture without its ending, which is often the old one", () => {
    expect(uploadTitle(["IMG_0005.JPG"])).toBe("IMG_0005");
    expect(uploadTitle(["plan.v2.heic", "b.pdf"])).toBe("plan.v2 and 1 more");
    expect(uploadTitle([".png"])).toBe(".png");
    expect(uploadTitle([" .webp"])).toBe(" .webp");
    expect(uploadTitle(["my photo .webp"])).toBe("my photo ");
    expect(uploadTitle(["png"])).toBe("png");
  });
  it("says what kind of file it is by its name, never by a type made for storing", () => {
    const stored = "application/octet-stream";
    expect(fileKind({ name: "notes.md", type: stored })).toBe("MD");
    expect(fileKind({ name: "clip.mp4", type: "video/mp4" })).toBe("MP4");
    expect(fileKind({ name: "scan", type: "application/pdf" })).toBe("PDF");
    expect(fileKind({ name: "notes", type: stored })).toBe("File");
    expect(fileKind({ name: "report.2026", type: stored })).toBe("File");
  });
});

describe("markdown editing", () => {
  it("wraps the selection", () => {
    expect(wrapSelection({ text: "make it bold", start: 8, end: 12 }, "**", "**")).toEqual({
      text: "make it **bold**",
      start: 10,
      end: 14,
    });
    expect(wrapSelection({ text: "", start: 0, end: 0 }, "**", "**", "bold")).toEqual({ text: "**bold**", start: 2, end: 6 });
  });
  it("prefixes the current line", () => {
    expect(prefixLine({ text: "one\ntwo", start: 5, end: 5 }, "## ")).toEqual({ text: "one\n## two", start: 8, end: 8 });
    expect(prefixLine({ text: "one", start: 0, end: 0 }, "- ")).toEqual({ text: "- one", start: 2, end: 2 });
  });
});

it("drops only the last drawing extension from a suggested upload name", () => {
  expect(uploadTitle(["my-plan.v2.EXCALIDRAW"])).toBe("my-plan.v2");
  expect(uploadTitle(["map.png.excalidraw"])).toBe("map.png");
  expect(uploadTitle(["map.excalidraw.json"])).toBe("map.excalidraw.json");
});
