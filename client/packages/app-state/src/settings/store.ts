import type { AccessRequest, Grant, Machine, Mute, PairApproveOutput, PendingPairing, Session } from "@cadenza/app-transport/api";
import type { Client } from "@cadenza/app-transport";
import { grantAgain, type GrantAgain } from "../artifact/access.ts";
import { agentsEditOf } from "./agentsEdit.ts";
import { stillEditsLine, stillReadsLine } from "../artifact/editing.ts";
import { DEFAULT_LEVEL } from "./levels.ts";
import { normalizeCode } from "./machines.ts";

/** Everything Settings shows about machines and access, as the server last said. */
export interface SettingsState {
  loaded: boolean;
  error: unknown;
  level: number;
  /** "Edit without asking": own or each_other; nothing on a server that doesn't know it. */
  agentsEdit?: string;
  machines: Machine[];
  sessions: Session[];
  grants: Grant[];
  mutes: Mute[];
  requests: AccessRequest[];
  /** Artifact titles by id, for grants and requests (the API sends ids only). */
  titles: ReadonlyMap<string, string>;
}

const empty: SettingsState = {
  loaded: false,
  error: null,
  level: DEFAULT_LEVEL,
  machines: [],
  sessions: [],
  grants: [],
  mutes: [],
  requests: [],
  titles: new Map(),
};

const RELOAD_ON = /^(machine\.|access\.)/;

/** True when a change from the server touches what Settings shows. */
export function settingsEvent(kind: string): boolean {
  return RELOAD_ON.test(kind);
}

/** Machines, sessions and access for Settings; every change loads everything again, so it shows the server's truth. */
export class SettingsStore {
  private state: SettingsState = empty;
  private readonly listeners = new Set<() => void>();
  private loading: Promise<void> | null = null;
  private next: Promise<void> | null = null;

  constructor(private readonly client: Client) {}

  subscribe = (f: () => void): (() => void) => {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  };

  getState = (): SettingsState => this.state;

  /** Loads everything; concurrent calls share one load. */
  load(): Promise<void> {
    this.loading ??= this.fetchAll().finally(() => {
      this.loading = null;
    });
    return this.loading;
  }

  /** Loads again after something changed: a load already running may have read before that, so one more follows it. */
  reload(): Promise<void> {
    if (!this.loading) return this.load();
    this.next ??= this.loading.then(() => {
      this.next = null;
      return this.load();
    });
    return this.next;
  }

  /** Sets the access level; returns the level it had before, for Undo. */
  async setLevel(level: number): Promise<number> {
    const was = this.state.level;
    const out = await this.client.call("access-level", { body: { level } });
    this.set({ level: out.level, grants: out.grants });
    return was;
  }

  /** Sets "Edit without asking"; returns the choice it had before, for Undo. */
  async setAgentsEdit(agents_edit: string): Promise<string | undefined> {
    const was = this.state.agentsEdit;
    const out = await this.client.call("access-agents-edit", { body: { agents_edit } });
    this.set({ agentsEdit: agentsEditOf(out) });
    return was;
  }

  /** Approves a pairing code and names the machine. */
  async pair(code: string, name: string): Promise<PairApproveOutput> {
    const out = await this.client.call("pair-approve", { body: { code: normalizeCode(code), name: name.trim() } });
    await this.reload();
    return out;
  }

  /** Pairings waiting on this server for the owner's approval. */
  async pendingPairings(): Promise<PendingPairing[]> {
    const out = await this.client.call("discover-pending");
    return out.pending;
  }

  async renameMachine(id: string, name: string): Promise<void> {
    await this.client.call("machine-rename", { params: { id }, body: { name: name.trim() } });
    await this.reload();
  }

  async removeMachine(id: string): Promise<void> {
    await this.client.call("machine-remove", { params: { id } });
    await this.reload();
  }

  async revokeSession(id: string): Promise<void> {
    await this.client.call("session-revoke", { params: { id } });
    await this.reload();
  }

  async removeGrant(id: string): Promise<string | undefined> {
    const g = this.state.grants.find((x) => x.id === id);
    await this.client.call("grant-remove", { params: { id } });
    await this.reload();
    if (g?.scope !== "session") return undefined;
    // The permission is gone either way: without an answer nothing more is said.
    const access = await this.client.call("artifact-access", { params: { id: g.artifact_id } }).catch(() => undefined);
    return access && (stillEditsLine(g.subject_id, access) ?? stillReadsLine(g.subject_id, access, this.state.level, this.state));
  }

  /** Undo for Remove: gives the same permission again. */
  async restoreGrant(g: GrantAgain): Promise<void> {
    await this.client.call("grant-add", { body: grantAgain(g) });
    await this.reload();
  }

  /** Refuses access requests from every session on a machine. */
  async muteMachine(machineId: string): Promise<void> {
    await this.client.call("mute-add", { body: { scope: "machine", subject_id: machineId } });
    await this.reload();
  }

  async unmute(id: string): Promise<void> {
    await this.client.call("mute-remove", { params: { id } });
    await this.reload();
  }

  /** Answers an access request: allow, allow-edit, allow-session, deny, deny-mute-session or deny-mute-machine. */
  async decide(id: string, decision: string): Promise<void> {
    await this.client.call("access-request-decide", { params: { id }, body: { decision } });
    await this.reload();
  }

  private async fetchAll(): Promise<void> {
    try {
      const c = this.client;
      const [access, machines, sessions, grants, mutes, requests] = await Promise.all([
        c.call("access"),
        c.call("machines"),
        c.call("sessions"),
        c.call("grants"),
        c.call("mutes"),
        c.call("access-requests"),
      ]);
      this.set({
        loaded: true,
        error: null,
        level: access.level,
        agentsEdit: agentsEditOf(access),
        machines: machines.machines,
        sessions: sessions.sessions,
        grants: grants.grants,
        mutes: mutes.mutes,
        requests: requests.requests,
        titles: await this.fetchTitles(requests.requests, grants.grants),
      });
    } catch (error) {
      this.set({ loaded: true, error });
    }
  }

  /** Titles of artifacts with grants or waiting requests, from the library; best effort. */
  private async fetchTitles(requests: AccessRequest[], grants: Grant[]): Promise<Map<string, string>> {
    const titles = new Map(this.state.titles);
    const missing = new Set(requests.map((r) => r.artifact_id));
    // A request usually has its title under Needs you. Only look further if a title is still missing.
    const needed = new Set([...missing, ...grants.map((g) => g.artifact_id)]);
    const read = async (query: { need?: boolean; also?: string }) => {
      const page = await this.client.call("library", { query: { ...query, limit: 200 } }).catch(() => null);
      for (const item of page?.items ?? []) {
        titles.set(item.id, item.title);
        needed.delete(item.id);
        missing.delete(item.id);
      }
    };
    const need = { need: true },
      readable = { also: "readable" };
    for (const query of missing.size ? [need, readable] : [readable, need]) {
      if (!needed.size) break;
      await read(query);
    }
    // Readable and Needs you describe the owner's work, not a member's requests.
    let cursor = "";
    while (missing.size) {
      const query = { who: "shared", originals: true, archived: true, limit: 200, cursor };
      const page = await this.client.call("library", { query }).catch(() => null);
      if (!page) break;
      for (const item of page.items) {
        if (missing.delete(item.id)) titles.set(item.id, item.title);
      }
      if (!page.next || page.next === cursor) break;
      cursor = page.next;
    }
    return titles;
  }

  private set(patch: Partial<SettingsState>): void {
    this.state = { ...this.state, ...patch };
    for (const f of this.listeners) f();
  }
}
