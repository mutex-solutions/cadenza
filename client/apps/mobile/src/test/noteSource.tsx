// A note server and its connection, including changes made by other people.
import { act } from "@testing-library/react-native";
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient, type SyncEngine } from "@cadenza/app-transport";
import type { ArtifactAccess, SentCopy } from "@cadenza/app-transport/api";
import type { NotePlace } from "../features/note/NoteScreen";
import { aSource } from "./shellSources";

export const HOME = aSource("https://home.test", "Home");

const EVERYONE: ArtifactAccess = { artifact_id: "t", rule: "agents", hidden: false, readers: 2, editors: [], grants: [] };

/** A source: the stand-in server, a client to it, and a sync engine the test speaks through. */
export function source(level = 2, features = ["editing", "notes"]) {
  const says = {
    features,
    access: EVERYONE,
    sharingDown: false,
    copies: [] as Partial<SentCopy>[],
    people: [] as object[],
    questions: [] as object[],
    sharing: { role: "owner", owner: {} } as object,
    closed: false,
    readOnly: false,
    /** Why a save of a note is refused. */
    refuses: "",
  };
  const server = noteServer((call) => {
    if (says.closed && /\/(threads|artifacts)\/t_1\b/.test(call.path))
      return { status: 404, body: { error: { kind: "not_found", message: "gone" } } };
    if (says.refuses && call.method === "POST" && call.path.endsWith("/drafts"))
      return { status: 400, body: { error: { kind: "invalid", message: says.refuses } } };
    if (says.readOnly && call.method === "POST" && call.path.endsWith("/note"))
      return { status: 404, body: { error: { kind: "not_found", message: "Not found." } } };
    if (/\/artifacts\/[^/]+\/access$/.test(call.path)) return { body: says.access };
    if (/\/artifacts\/[^/]+\/copies$/.test(call.path)) return { body: { copies: says.copies } };
    if (/\/artifacts\/[^/]+\/sharing$/.test(call.path))
      return says.sharingDown
        ? { status: 503, body: { error: { kind: "internal", message: "Unavailable" } } }
        : { body: { ...says.sharing, people: says.people } };
    if (/\/copies\/[^/]+\/update$/.test(call.path)) return { body: {} };
    if (features.includes("mentions") && call.path.endsWith("/mentions"))
      return { body: call.path.includes("/settings/") ? { level: "view" } : { items: says.questions } };
    if (call.path.endsWith("/access")) return { body: { level, new_readers: 0, readers: 0, agents: [] } };
    if (call.path === "/api/v1/version") return { body: { version: "0.3.5", features: says.features } };
    return undefined;
  });
  const client = createClient({ fetch: server.fetch });
  const heard = { state: new Set<() => void>(), events: new Set<(e?: Told) => void>() };
  let connection = "live";
  const sync = {
    getState: () => ({ connection }),
    subscribe: (f: () => void) => (heard.state.add(f), () => heard.state.delete(f)),
    onChange: (f: (e?: Told) => void) => (heard.events.add(f), () => heard.events.delete(f)),
  } as unknown as SyncEngine;
  const files = { picture: async (f: { sha256: string }) => `data:image/png;base64,${f.sha256.slice(0, 4)}` };
  const place: NotePlace = { id: HOME.id, name: "Home", client, sync, files };
  return {
    server,
    says,
    client,
    place,
    /** The source is away, or back. */
    async reach(up: boolean) {
      server.state.down = !up;
      connection = up ? "live" : "offline";
      await act(async () => heard.state.forEach((f) => f()));
    },
    async levelChanged() {
      await act(async () => heard.events.forEach((f) => f({ kind: "access.level" })));
    },
    async resync() {
      await act(async () => heard.events.forEach((f) => f()));
    },
    /** The source tells of a change to a note. */
    async tell(thread: string, ref?: string) {
      await act(async () => heard.events.forEach((f) => f({ kind: "draft.changed", thread, ref })));
    },
  };
}

type Told = { kind: string; thread?: string; ref?: string };
