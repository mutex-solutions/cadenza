import type { AccessRequest, ArtifactAccess, QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { act, fireEvent } from "@testing-library/react";
import { ToastView } from "@cadenza/ui-web";
import { KeyProvider } from "../../../app/keys.tsx";
import { makeServices, renderWith, thread, threadView, type Routes } from "../../../app/test/helpers.tsx";
import ArtifactPage from "../ArtifactPage.tsx";

/** Presses a key on the page; a capital letter comes with shift, as on a keyboard. */
export const key = (k: string, extra: KeyboardEventInit = {}) =>
  act(() => void fireEvent.keyDown(document.body, { key: k, shiftKey: k.length === 1 && k !== k.toLowerCase(), ...extra }));

export const machines = { machines: [{ id: "m_1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 1 }] };
const sessions = {
  sessions: [{ id: "s_3f2abc", machine_id: "m_1", machine: "vm0", agent: "codex", repo: "shop-web", created_at: 0, last_used_at: 0 }],
};

export function access(extra: Partial<ArtifactAccess> = {}): ArtifactAccess {
  return { artifact_id: "t1", rule: "follow", hidden: false, grants: [], editors: [], readers: 0, ...extra };
}

export function question(id: string, extra: Partial<QuestionView> = {}): QuestionView {
  return {
    id,
    post_id: "p_1",
    text_html: "<p>Retry or quarantine?</p>",
    choices: ["Retry once", "Quarantine both"],
    waiting: true,
    status: "open",
    created_at: Date.now() - 60_000,
    ...extra,
  };
}

export function request(id: string, extra: Partial<AccessRequest> = {}): AccessRequest {
  return {
    id,
    artifact_id: "t1",
    session_id: "s_3f2abc",
    machine_id: "m_1",
    reason: "I need the copy rules",
    wants: "read",
    status: "open",
    created_at: Date.now() - 120_000,
    expires_at: Date.now() + 23 * 3600_000,
    ...extra,
  };
}

/** Renders the artifact page for t1 against fake server routes; the defaults answer every call it makes. */
export function openArtifact(
  view: ThreadView = threadView("t1"),
  routes: Routes = {},
  opts: { access?: ArtifactAccess; requests?: AccessRequest[] } = {},
) {
  let current = view;
  const made = makeServices({
    "GET /api/v1/threads/t1": () => ({ body: current }),
    "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    "GET /api/v1/artifacts/t1/access": () => ({ body: opts.access ?? access() }),
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: opts.requests ?? [] } }),
    "GET /api/v1/machines": () => ({ body: machines }),
    "GET /api/v1/sessions": () => ({ body: sessions }),
    "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
    "GET /api/v1/artifacts/t1/copies": () => ({ body: { copies: [] } }),
    ...routes,
  });
  renderWith(
    <KeyProvider>
      <ArtifactPage id="t1" />
      <ToastView toaster={made.services.toaster} />
    </KeyProvider>,
    made.services,
  );
  return { ...made, update: (v: ThreadView) => (current = v) };
}

export function ownView(kind: "canvas" | "upload", extra: Partial<ThreadView["thread"]> = {}): ThreadView {
  return threadView("t1", { thread: thread("t1", { title: "Copy rules", kind, agent: "", machine: "", ...extra }) });
}

export { threadView };
