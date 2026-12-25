// A fake server's drafts of one canvas, for tests of editors that meet each other.
import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { DraftHold } from "../artifact/drafts.ts";

type Routes = Parameters<typeof fakeFetch>[0];

export const error = (status: number, kind: string) => ({ status, body: { error: { kind, message: kind } } });
export const gone = error(404, "not_found");

export interface Sent {
  id?: string;
  new_id?: string;
  artifact_id?: string;
  body: string;
  revision?: number;
  base_version?: number;
}

const readerCounts: Routes = {
  "GET /api/v1/access": () => ({ body: { level: 4, new_readers: 5 } }),
  "GET /api/v1/artifacts/t_1/access": () => ({ body: { readers: 1 } }),
};

/** Why a server that compares versions doesn't publish: the draft was saved again, or the canvas has another version by now. */
function publishRefusal(url: string, d: Sent, version: number) {
  const query = new URL(url, "http://x").searchParams;
  const [from, base] = [query.get("revision"), query.get("base_version")];
  if (from && Number(from) !== d.revision) return error(409, "conflict");
  if (!base || !d.artifact_id || Number(base) === version) return undefined;
  return { status: 409, body: { error: { kind: "conflict", message: "newer version", artifact_id: d.artifact_id } } };
}

function serverState() {
  return {
    drafts: new Map<string, Sent & { title: string; revision: number }>(),
    down: false,
    refuseDiscard: false,
    loseAnswers: false,
    canvas: true,
    features: ["editing"],
    published: [] as { canvas?: string; body: string }[],
    versions: ["v1"],
    title: "T",
    /** Who made the versions, on a server that says so. */
    by: undefined as object | undefined,
    saves: 0,
    /** What happens elsewhere just before the next discard or publish arrives. */
    before: undefined as (() => void) | undefined,
  };
}

/** A server's drafts, checking revisions as 0.3.2 does or, when old, replacing whatever a save meets as 0.3.1 did. */
export function draftServer(old: boolean) {
  const state = serverState();
  const { drafts } = state;
  const elsewhere = () => {
    const act = state.before;
    state.before = undefined;
    act?.();
  };
  const seen = <T extends { revision: number }>({ revision, ...d }: T) => (old ? d : { ...d, revision });
  const ofCanvas = (id?: string) => (id ? [...drafts].find(([, d]) => d.artifact_id === id)?.[0] : undefined);
  const answers = (id: string): Routes => ({
    [`GET /api/v1/drafts/${id}`]: () => {
      const d = drafts.get(id);
      return d ? { body: { files: [], ...seen(d), id } } : gone;
    },
    [`DELETE /api/v1/drafts/${id}`]: (c) => {
      elsewhere();
      if (state.refuseDiscard) return error(500, "internal");
      if (!old && Number(new URL(c.url, "http://x").searchParams.get("revision")) !== drafts.get(id)?.revision)
        return error(409, "conflict");
      return drafts.delete(id) ? { body: {} } : gone;
    },
    [`POST /api/v1/drafts/${id}/publish`]: (c) => {
      elsewhere();
      const d = drafts.get(id);
      if (!d) return gone;
      const refused = old ? undefined : publishRefusal(c.url, d, state.versions.length);
      if (refused) return refused;
      drafts.delete(id);
      state.published.push({ canvas: d.artifact_id, body: d.body });
      if (d.artifact_id) state.versions.push(d.body);
      return { body: { artifact_id: "t_1", post_id: "p", version: state.versions.length } };
    },
  });
  const routes: Routes = {
    "GET /api/v1/drafts": () => ({
      body: {
        drafts: [...drafts].map(([id, d]) => ({ id, artifact_id: d.artifact_id, title: d.title })),
        ...(old ? {} : { revisions: true }),
      },
    }),
    ...readerCounts,
    "GET /api/v1/version": () => ({ body: { features: state.features } }),
    "GET /api/v1/threads/t_1": () => ({
      body: { thread: { title: state.title }, posts: state.versions.map((summary, i) => ({ seq: i + 1, summary, made_by: state.by })) },
    }),
    "POST /api/v1/drafts": (c) => {
      if (state.down) throw new TypeError("network");
      const b = c.body as Sent & { title: string };
      if (b.id ? !drafts.has(b.id) : b.artifact_id && !state.canvas) return gone;
      if (!old && !b.id && b.new_id && drafts.has(b.new_id)) return error(409, "conflict");
      const at = b.id ?? ofCanvas(b.artifact_id);
      const was = at ? drafts.get(at) : undefined;
      if (!old && b.revision !== undefined && b.revision !== (was?.revision ?? 0)) return error(409, "conflict");
      state.saves += 1;
      const id = at ?? ((!old && b.new_id) || `d_${state.saves}`);
      Object.assign(routes, answers(id));
      const revision = (was?.revision ?? 0) + 1;
      const base_version = old ? undefined : (b.base_version ?? was?.base_version);
      drafts.set(id, { ...b, artifact_id: was ? was.artifact_id : b.artifact_id, revision, base_version });
      if (state.loseAnswers) throw new TypeError("network");
      return { body: seen({ id, updated_at: 1, revision }) };
    },
  };
  const f = fakeFetch(routes);
  const editor = async (artifactId?: string, draftId?: string) => {
    const h = new DraftHold(createClient({ fetch: f.fetch }), artifactId);
    await h.open(draftId);
    return h;
  };
  return { state, editor, bodies: () => [...drafts.values()].map((d) => d.body), fetch: f.fetch };
}
