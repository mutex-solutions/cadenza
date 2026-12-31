// A library with every case a row has to carry: 36 artifacts of five weeks, on Sunday 27 December 2026 at 20:00.
import type { LibraryItem } from "@cadenza/app-transport/api";

export const ROWS_NOW = new Date(2026, 11, 27, 20).getTime();

const MIN = 60_000;
const HOUR = 60 * MIN;
const day = (month: number, date: number, hour: number, minute = 0) => new Date(2026, month - 1, date, hour, minute).getTime();
const BROWSER = "Chrome on Linux";

let n = 0;
type More = Partial<LibraryItem>;
const row = (title: string, at: number, more: More): LibraryItem => ({
  id: `a${n++}`,
  title,
  status: "active",
  machine: "",
  agent: "",
  posts: 1,
  kind: "post",
  open_questions: 0,
  updated_at: at,
  author: "agent",
  groups: { client: "yours", author: "agents" },
  ...more,
});

/** An agent's work, at its usual access; by: the agent, its session and its project. */
function made(title: string, template: string, by: string, at: number, more: More = {}): LibraryItem {
  const [agent = "", session = "", repo = ""] = by.split(" ");
  const machine = agent === "gemini" ? "vm0" : "macbook";
  return row(title, at, {
    ...(template && { template }),
    agent,
    machine,
    machine_id: machine,
    session_id: `s_${session}`,
    ...(repo && { repo }),
    groups: { client: `m:${machine}`, author: "agents" },
    access: { mode: "machine", machine, grants: 0, usual: true },
    ...more,
  });
}

/** Your own, which only you read. */
const own = (title: string, at: number, more: More): LibraryItem =>
  row(title, at, {
    author: "owner",
    client_name: BROWSER,
    groups: { client: `c:${BROWSER}`, author: "yours" },
    access: { mode: "only_you", grants: 0, usual: true },
    ...more,
  });
const note = (version: number): More => ({
  kind: "canvas",
  canvas_version: version,
  posts: version,
  access: { mode: "only_you", grants: 0, title_only: false, usual: true },
});
const file = (ext: string, kilobytes: number, meta = "", count = 1): More => ({
  kind: "upload",
  files: { count, ext, type: "", size: kilobytes * 1024, ...(meta && { meta }) },
});
const wantsOK: More = { status: "ready", wants_ok: true, needs_you: true };
const asks: More = { open_questions: 1, needs_you: true };
const theirs: More = { author: "shared", groups: { client: "shared", author: "shared" } };

export const LIBRARY_ROWS: readonly LibraryItem[] = [
  made("Checkout: approve the mobile layout before the release", "ui-change", "claude-code 3f2a shop-web", ROWS_NOW - 15 * MIN, {
    posts: 2,
    ...wantsOK,
  }),
  own("Ý tưởng cho trang chủ mới", ROWS_NOW - 50 * MIN, note(0)),
  made("Checkout test results: Android", "test-report", "codex 9c1d shop-web", ROWS_NOW - 70 * MIN),
  made("Checkout test results: iOS", "test-report", "codex 9c1d shop-web", ROWS_NOW - 125 * MIN),
  made("Kế hoạch chuyển trang thanh toán sang API v2", "plan", "claude-code 3f2a shop-web", ROWS_NOW - 200 * MIN, {
    posts: 3,
    ...asks,
  }),
  own("Sơ đồ luồng đặt hàng", ROWS_NOW - 5 * HOUR, { kind: "drawing", posts: 4 }),
  made("Nightly benchmark: the library list at 10,000 artifacts", "data-report", "gemini 2k8m bench", ROWS_NOW - 390 * MIN),
  made("Deployment notes for the payments service", "research", "claude-code 7be0 shop-api", day(12, 26, 21, 40)),
  made(
    "Báo cáo lỗi: giỏ hàng trống sau khi đăng nhập và thanh toán bằng thẻ quốc tế trên điện thoại",
    "bug-fix",
    "codex 41aa shop-web",
    day(12, 26, 17, 5),
    { posts: 2 },
  ),
  own("launch-plan.docx", day(12, 26, 15, 30), { ...file("docx", 906), wants_read: "codex", needs_you: true }),
  made("Release checklist: v0.3.15", "release-notes", "claude-code 7be0 shop-api", day(12, 26, 11, 15), {
    posts: 2,
    starred: true,
    status: "approved",
  }),
  made("Orders API: move the list queries to sqlc", "code-change", "gemini x91p shop-api", day(12, 26, 9)),
  made("Checkout redesign: before and after, the cart page", "ui-change", "claude-code c20f shop-web", day(12, 25, 16, 20), {
    posts: 2,
    public: true,
    published_by: { agent: "claude-code", at: day(12, 25, 16, 40) },
  }),
  made("Checkout redesign: before and after, the payment page", "ui-change", "claude-code c20f shop-web", day(12, 25, 15, 50)),
  own("Ghi chú họp nhóm: ưu tiên quý 1", day(12, 24, 10), { ...note(3), starred: true }),
  made("Search: why the Vietnamese words lost their marks", "bug-fix", "codex 5d7e", day(12, 24, 9, 10)),
  made("Tóm tắt phản hồi của khách hàng tháng 12", "research", "claude-code b3a9", day(12, 23, 14), { shared_with: 3, invited: 1 }),
  made("Pick a job queue for the email sender", "options", "opencode 4ojq shop-api", day(12, 23, 11, 30), asks),
  own("Onboarding: screen recording of the first run", day(12, 22, 18), {
    ...file("mp4", 14 * 1024),
    client_name: "Pixel 9 (Cadenza app)",
    groups: { client: "c:Pixel 9 (Cadenza app)", author: "yours" },
  }),
  row("Pricing page copy, second pass", day(12, 22, 9, 45), {
    ...theirs,
    ...note(6),
    role: "view",
    from: { id: "u_minh", name: "Minh Tran", handle: "minh" },
  }),
  made("Database migration plan: orders to PostgreSQL 17", "plan", "claude-code e81c shop-api", day(12, 21, 13), {
    posts: 4,
    status: "changes_requested",
  }),
  row("Q1 budget: what we agreed", day(12, 20, 15), {
    ...theirs,
    template: "plan",
    from: { id: "u_linh", name: "Linh Pham", handle: "linh" },
  }),
  made("Database migration plan: users and sessions", "plan", "claude-code e81c shop-api", day(12, 19, 16), {
    posts: 2,
    status: "approved",
  }),
  made("Weekly numbers: sign-ups and paid plans", "data-report", "codex 0fa2", day(12, 18, 8), { starred: true }),
  made("Notes from the planning call", "", " 88e2", day(12, 17, 10)),
  made("Hướng dẫn cài đặt máy chủ cho nhóm", "@pages", "claude-code 66d1 docs", day(12, 16, 10), { posts: 2, public: true }),
  own("Brand photos for the launch", day(12, 15, 12), {
    ...file("jpg", 8 * 1024, "", 3),
    access: { mode: "machine", machine: "vm0", grants: 0, usual: false },
  }),
  made("Plan: retire the v1 orders table", "plan", "claude-code a7c4 shop-api", day(12, 12, 15), wantsOK),
  made("API keys: the runbook for rotating them", "plan", "claude-code a7c4 shop-api", day(12, 11, 9), {
    ...wantsOK,
    access: { mode: "machine", machine: "macbook", grants: 2, first_grant: "codex", usual: false },
  }),
  made("Incident review: slow checkout on 9 December", "incident", "codex 1b9e shop-api", day(12, 10, 11), {
    access: { mode: "only_you", grants: 0, title_only: false, usual: false },
  }),
  own("Contract with the agency", day(12, 9, 9), { ...note(2), invited: 1 }),
  made("Design review: empty states across the app", "design-review", "claude-code d05b shop-web", day(12, 8, 14), {
    posts: 3,
    access: { mode: "all", grants: 0, usual: false },
  }),
  own("invoice-template-2026.pdf", day(12, 4, 9), file("pdf", 212, "3 pages")),
  own("Roadmap: what ships before the new year", day(11, 28, 10), { ...note(8), starred: true }),
  made("Security review: sign-in with passkeys", "research", "codex 1b9e shop-api", day(11, 21, 16), {
    status: "approved",
    access: { mode: "creator", grants: 0, usual: false },
  }),
  made("Kiểm thử tải: 500 người dùng cùng lúc", "test-report", "gemini 7tqa bench", day(11, 14, 9)),
];
