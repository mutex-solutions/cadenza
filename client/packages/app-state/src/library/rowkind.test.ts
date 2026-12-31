import { describe, expect, it } from "vitest";
import { libraryItem } from "@cadenza/app-transport/test/fakes";
import { accessLabel, publicSign, foundVersion, rowFound, rowNeed, rowThumb, rowVerdict, templateLabel, type RowItem } from "./rowkind.ts";
import { rowWhat } from "./rowWhat.ts";
import { rowFacts } from "./facts.ts";
import { artifactMeta } from "../artifact/heading.ts";

const item = (over: Partial<RowItem> = {}): RowItem => ({ ...libraryItem("a"), ...over });

it("calls a page by the title of the template it was made with, on its row and under its heading", () => {
  const made = { template: "bao-cao-tuan", template_title: "Báo cáo tuần" };
  expect(rowFacts(item({ kind: "page", ...made }), { now: 1 }).type).toBe("Báo cáo tuần");
  expect(rowWhat({ kind: "page", posts: 2, ...made } as RowItem)).toBe("Báo cáo tuần · version 2");
  expect(rowWhat({ kind: "page", posts: 1, template: "bao-cao-tuan" } as RowItem)).toBe("Bao cao tuan");
  expect(artifactMeta({ kind: "page", updated_at: 1, posts: 1, ...made }, 1)).toMatch(/^Báo cáo tuần · /);
});

describe("row kind line", () => {
  it("names the template, with the version", () => {
    expect(rowWhat(item({ template: "ui-change" }))).toBe("Before & after");
    expect(rowWhat(item({ template: "ui-change", posts: 2 }))).toBe("Before & after · version 2");
    expect(rowWhat(item({ template: "perf-compare" }))).toBe("Before & after, in numbers");
    expect(rowWhat(item({ template: "test-report", status: "changes_requested" }))).toBe("Test report · changes requested");
    expect(templateLabel("my-own_template")).toBe("My own template");
    expect(templateLabel("@pages")).toBe("Pages");
  });

  it("counts versions as the tabs do, without the posts that only ask", () => {
    expect(rowWhat(item({ template: "plan", posts: 4, question_posts: 2 }))).toBe("Plan · version 2");
    expect(rowWhat(item({ template: "plan", posts: 2, question_posts: 1 }))).toBe("Plan");
    expect(rowWhat(item({ template: "decision", posts: 2, question_posts: 2 }))).toBe("Decision");
  });

  it("describes uploads and canvases by their files and version", () => {
    expect(
      rowWhat(item({ kind: "upload", files: { count: 1, ext: "pdf", type: "application/pdf", size: 2_400_000, meta: "12 pages" } })),
    ).toBe("PDF · 12 pages · 2.3 MB");
    expect(rowWhat(item({ kind: "upload", files: { count: 3, ext: "png", type: "image/png", size: 840_000 } }))).toBe("3 files · 820 KB");
    expect(rowWhat(item({ kind: "upload" }))).toBe("File");
    expect(rowWhat(item({ kind: "canvas", canvas_version: 3 }))).toBe("Note · version 3");
    expect(rowWhat(item({ kind: "canvas", canvas_version: 0 }))).toBe("Note · not published");
  });

  it("names files an agent posted as they are by their type, not by a version count", () => {
    const files = { count: 1, ext: "png", type: "image/png", size: 120_000 };
    expect(rowWhat(item({ files }))).toBe("PNG · 117 KB");
    expect(rowWhat(item({ files, posts: 2 }))).toBe("PNG · 117 KB · version 2");
    expect(rowWhat(item({ files, template: "ui-change" }))).toBe("Before & after");
  });
});

describe("where a search found its words", () => {
  it("names the page, or the kind of place", () => {
    expect(rowFound(item({ found: { in: "text", post: "p_1", page: "plan", page_title: "Kế hoạch" } }))).toBe("Found on page “Kế hoạch”");
    expect(rowFound(item({ found: { in: "text", post: "p_1" } }))).toBe("Found in the text");
    expect(rowFound(item({ found: { in: "question" } }))).toBe("Found in a question");
    expect(rowFound(item({ found: { in: "answer" } }))).toBe("Found in what you wrote");
    expect(rowFound(item({ found: { in: "reply" } }))).toBe("Found in the agent’s reply");
  });

  it("says nothing without a search, from an older server, or for a place it doesn't know", () => {
    expect(rowFound(item())).toBe("");
    expect(rowFound(item({ found: { in: "file" } }))).toBe("");
  });

  it("opens the version the words are in, and nothing special for another place", () => {
    expect(foundVersion(item({ found: { in: "text", post: "p_1" } }))).toBe("p_1");
    expect(foundVersion(item({ found: { in: "answer" } }))).toBeUndefined();
    expect(foundVersion(item())).toBeUndefined();
  });

  it("doesn't say that you wrote an answer in somebody else's artifact", () => {
    const from = { id: "o", handle: "mai", name: "Mai" };
    expect(rowFound(item({ author: "shared", role: "edit", from, found: { in: "answer" } }))).toBe("Found in an answer");
    expect(rowFound(item({ found: { in: "answer" } }))).toBe("Found in what you wrote");
  });
});

describe("row thumbnail", () => {
  it("shows an image, the extension, bars for numbers, or text lines", () => {
    expect(rowThumb(item({ thumb_url: "/x.png" }))).toEqual({ kind: "image", url: "/x.png" });
    expect(rowThumb(item({ kind: "upload", files: { count: 1, ext: "pdf", type: "", size: 1 } }))).toEqual({ kind: "ext", label: "PDF" });
    expect(rowThumb(item({ kind: "upload", files: { count: 4, ext: "pdf", type: "", size: 1 } }))).toEqual({ kind: "ext", label: "4" });
    expect(rowThumb(item({ kind: "canvas" }))).toEqual({ kind: "canvas" });
    expect(rowThumb(item({ template: "data-report" }))).toEqual({ kind: "bars" });
    expect(rowThumb(item({ template: "plan" }))).toEqual({ kind: "text" });
    expect(rowThumb(item({ files: { count: 1, ext: "csv", type: "text/csv", size: 1 } }))).toEqual({ kind: "ext", label: "CSV" });
    expect(rowThumb(item({ template: "plan", files: { count: 1, ext: "csv", type: "text/csv", size: 1 } }))).toEqual({ kind: "text" });
  });
  it("shows the file's type when its picture could not load, and the picture again once it has a new link", () => {
    const png = item({ thumb_url: "/x.png", files: { count: 1, ext: "png", type: "image/png", size: 1 } });
    expect(rowThumb(png, "/x.png")).toEqual({ kind: "ext", label: "PNG" });
    expect(rowThumb({ ...png, thumb_url: "/y.png" }, "/x.png")).toEqual({ kind: "image", url: "/y.png" });
  });
});

describe("access line", () => {
  it("says who can read your own artifact", () => {
    expect(accessLabel(item())).toBe("");
    expect(accessLabel(item({ access: { mode: "only_you", grants: 0, title_only: false } }))).toBe("Only you");
    expect(accessLabel(item({ access: { mode: "all", grants: 0 } }))).toBe("All my agents");
    expect(accessLabel(item({ access: { mode: "machine", machine: "vm0", grants: 2 } }))).toBe("Agents on vm0 + 2 more");
    expect(accessLabel(item({ access: { mode: "only_you", grants: 2, first_grant: "codex on macbook" } }))).toBe(
      "Codex on macbook + 1 more",
    );
    // It speaks of agents only: the people stand beside it.
    expect(accessLabel(item({ access: { mode: "only_you", grants: 0, title_only: false }, shared_with: 3, invited: 1 }))).toBe("Only you");
  });
});

describe("what waits for you", () => {
  it("puts a review before a question, then read and publish requests (U-33)", () => {
    expect(rowNeed(item({ status: "ready", open_questions: 1 }))?.text).toBe("Codex wants your OK");
    expect(rowNeed(item({ open_questions: 1 }))?.text).toBe("Codex asks a question");
    expect(rowNeed(item({ open_questions: 1, wants_ok: true }))?.text).toBe("Codex wants your OK");
    // Another agent asks on Codex's artifact.
    expect(rowNeed(item({ open_questions: 1, asked_by: "gemini" }))?.text).toBe("Gemini asks a question");
    expect(rowNeed(item({ open_questions: 1, wants_ok: true, asked_by: "gemini" }))?.text).toBe("Gemini wants your OK");
    expect(rowNeed(item({ wants_read: "gemini" }))).toEqual({ text: "Gemini asks for access", icon: "key" });
    expect(rowNeed(item({ wants_publish: "claude-code" }))).toEqual({ text: "Claude Code wants to share", icon: "share" });
    expect(rowNeed(item({ author: "shared", needs_you: true }))?.text).toBe("Wants to share with you");
    expect(rowNeed(item())).toBeNull();
  });

  it("says approved once you approved it and nothing waits", () => {
    expect(rowVerdict(item({ status: "approved" }))).toBe("Approved");
    expect(rowVerdict(item({ status: "approved", open_questions: 1 }))).toBe("");
    expect(rowVerdict(item({ status: "changes_requested" }))).toBe("");
    expect(rowVerdict(item())).toBe("");
  });
});

it("names a drawing by version, not by its two files", () => {
  const row = item({ kind: "drawing", posts: 8, question_posts: 1, files: { count: 2, ext: "png", type: "image/png", size: 1200 } });
  expect(rowWhat(row)).toBe("Drawing · version 7");
  expect(rowWhat(item({ kind: "drawing", posts: 1 }))).toBe("Drawing · version 1");
});

it.each([{ kind: "canvas", canvas_version: 1 }, { kind: "post" }, { kind: "page" }, { kind: "drawing" }, { kind: "upload" }])(
  "gives the same title visibility to the library and its menu: $kind",
  (what) => {
    const row = (title_only?: boolean) => item({ ...what, access: { mode: "only_you", grants: 0, title_only } });
    expect(accessLabel(row(true))).toBe("Agents see the title");
    expect(accessLabel(row(false))).toBe("Only you");
    // An older server doesn't say it.
    expect(accessLabel(row())).toBe("No agent can read the text");
  },
);

it("says of an unpublished artifact that no agent sees it, also when an older server says more", () => {
  const row = (more: object) =>
    item({ kind: "canvas", canvas_version: 2, unpublished: true, access: { mode: "only_you", grants: 0, title_only: true }, ...more });
  expect(accessLabel(row({}))).toBe("Hidden from agents");
  expect(accessLabel(row({ access: { mode: "all", grants: 2 }, shared_with: 2 }))).toBe("Hidden from agents");
  expect(accessLabel(row({ canvas_version: 0, access: { mode: "only_you", grants: 0, title_only: false } }))).toBe("Only you");
});

it("shows the public sign until the last open page ends", () => {
  const by = { agent: "codex", at: 1 };
  expect(publicSign(item({}), 10)).toEqual({ open: false });
  expect(publicSign(item({ public: true }), 10)).toEqual({ open: true });
  expect(publicSign(item({ public: true, published_by: by, public_until: 11 }), 10)).toEqual({ open: true, by });
  expect(publicSign(item({ public: true, published_by: by, public_until: 10 }), 10)).toEqual({ open: false });
});
