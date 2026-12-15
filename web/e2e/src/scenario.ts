import type { Session } from "./agent.ts";

/**
 * The mock's scenario (design/app-web.html), as far as the real server can
 * hold it: two machines, five agent sessions, their artifacts, the questions
 * and reviews waiting for you, and access requests. Keys (s1, a1, …) are the
 * mock's ids, so a test can say "a3" as the test guide does.
 */

/** Agent sessions by mock id, with the machine each runs on. */
export const sessions = {
  s1: { machine: "vm0", agent: "claude-code", id: "e2e-s1-3f2a", repo: "shop-web" },
  s2: { machine: "vm0", agent: "gemini", id: "e2e-s2-81c0", repo: "shop-web" },
  s5: { machine: "vm0", agent: "claude-code", id: "e2e-s5-c7d1", repo: "cadenza" },
  s3: { machine: "macbook", agent: "codex", id: "e2e-s3-9c41", repo: "payments-api" },
  s4: { machine: "macbook", agent: "codex", id: "e2e-s4-5e02", repo: "payments-api" },
} as const satisfies Record<string, Session & { machine: MachineName }>;

export type MachineName = "vm0" | "macbook";
export type SessionKey = keyof typeof sessions;

/** How an artifact is posted: a built-in template, with fields over its example data. */
export interface ArtifactSeed {
  session: SessionKey;
  title: string;
  template: string;
  data?: Record<string, unknown>;
  /** Posted with --review: waits for Approve or Change… */
  review?: boolean;
  /** A question with choices asked about the post. */
  ask?: { text: string; choices: string[] };
  /** The agent marks the task done afterwards. */
  done?: boolean;
}

/** Oldest first, so the newest (a1) ends up on top, as in the mock. */
export const artifacts = {
  a8: { session: "s5", title: "Release notes 0.1.7", template: "release-notes", done: true, data: { version: "0.1.7" } },
  a7: { session: "s4", title: "Webhook outage, Dec 9", template: "incident", done: true },
  a6: { session: "s2", title: "Move orders queries to sqlc", template: "plan" },
  a5: { session: "s2", title: "Refunds by country, Q4", template: "data-report", done: true },
  a4: { session: "s3", title: "Payment retry backoff", template: "perf-compare", review: true },
  a3: {
    session: "s3",
    title: "Pick a job queue",
    template: "options",
    data: {
      question: "Which job queue should payments use?",
      options: [
        { title: "River (Postgres)", text: "Jobs live in the database we already run." },
        { title: "Asynq (Redis)", text: "Fast and well known." },
        { title: "Keep cron for now", text: "Do nothing for now." },
      ],
    },
  },
  a2: { session: "s1", title: "Checkout tests", template: "test-report", review: true },
  a1: {
    session: "s1",
    title: "Checkout redesign",
    template: "ui-change",
    review: true,
    ask: {
      text: "Keep the promo field open by default, or tuck it behind a “Have a code?” link?",
      choices: ["Open by default", "Behind a link", "Decide from the A/B test"],
    },
  },
} as const satisfies Record<string, ArtifactSeed>;

export type ArtifactKey = keyof typeof artifacts;

/** Arrives while the app is open (test guide lib-arrive, web-late). */
export const arriving = {
  a9: { session: "s1", title: "Promo field A/B test", template: "experiment" },
} as const satisfies Record<string, ArtifactSeed>;

/** Access requests: an agent on one machine asks to read work from the other (level 2, the default). */
export const requests = [
  { session: "s3", artifact: "a1", reason: "I want the checkout dates so the retry migration doesn't land in the same week." },
  {
    session: "s2",
    artifact: "a4",
    reason: "I'm moving the orders queries and want to know which checkout tests already fail, so I don't break them further.",
  },
] as const satisfies readonly { session: SessionKey; artifact: ArtifactKey; reason: string }[];

/** Your own uploads and canvases (owner artifacts), seeded once the server has the endpoints. */
export const ownArtifacts = {
  u1: { kind: "canvas", title: "Checkout copy rules", body: "# Checkout copy rules\n\nSay **Promo code**, never Coupon." },
  u2: { kind: "upload", title: "refunds-q4.csv", file: "country,refunds\nDE,412\nVN,288\nBR,251\nJP,97\n" },
  u3: { kind: "upload", title: "brand-guide.pdf", file: "%PDF-1.4\n% e2e brand guide\n" },
  u4: { kind: "upload", title: "launch-plan.docx", file: "launch plan" },
} as const;

export type OwnKey = keyof typeof ownArtifacts;
