// Sign-outs of other sources. A sign-out is noted before its tokens go, and forgotten once the source has answered: one
// that is out of reach hears of it later. The refresh token kept here only ends the sign-in, whoever is signed in by then.
import { refreshTokens } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { RegistryDeps } from "./sourceModel.ts";
import { OWED_KEY } from "./sourcesStart.ts";

/** A sign-in unused for this long is over on its server, so nothing is owed after it. */
const OWED_MAX_MS = 30 * 24 * 60 * 60 * 1000;

interface Owed {
  url: string;
  refresh: string;
  since: number;
}

/** An answer that settles nothing: the server failed, or said to try again later. */
const later = (status: number) => status === 0 || status === 429 || status >= 500;

export class OwedSignOuts {
  private readonly d: Pick<RegistryDeps, "shelf" | "fetch" | "exclusive">;
  private readonly now: () => number;
  /** A redirect never carries a token on to another address. */
  private readonly fetch: typeof fetch = (input, init) => this.d.fetch(input, { ...init, redirect: "error" });

  constructor(d: Pick<RegistryDeps, "shelf" | "fetch" | "exclusive">, now: () => number) {
    this.d = d;
    this.now = now;
  }

  private read(): Owed[] {
    try {
      const list = JSON.parse(this.d.shelf.getItem(OWED_KEY) ?? "[]") as Owed[];
      return list.filter((o) => typeof o.url === "string" && typeof o.refresh === "string" && typeof o.since === "number");
    } catch {
      return [];
    }
  }

  private write(list: Owed[]): void {
    try {
      if (list.length > 0) this.d.shelf.setItem(OWED_KEY, JSON.stringify(list));
      else this.d.shelf.removeItem(OWED_KEY);
    } catch {
      /* storage blocked: the source is asked once */
    }
  }

  /** Puts next in the place of the entry with this refresh token, or takes the entry out. */
  private replace(refresh: string, next?: Owed): void {
    this.write(this.read().flatMap((o) => (o.refresh === refresh ? (next ?? []) : o)));
  }

  /** Forgets them all: this server doesn't let its web app reach other sources any more. */
  clear(): void {
    this.write([]);
  }

  /** Notes the sign-in at url and ends it, with its access token when there still is one. */
  end(url: string, refresh: string, access: string | null): Promise<void> {
    const owed = { url, refresh, since: this.now() };
    this.write([...this.read(), owed]);
    return this.settle(owed, access);
  }

  /** Tries every sign-out still owed; those out of reach wait for the next time. */
  retry(): void {
    for (const o of this.read()) void this.settle(o, null);
  }

  private async settle(o: Owed, access: string | null): Promise<void> {
    // One tab at a time: a refresh token used twice reads as a stolen one.
    const exclusive = this.d.exclusive ?? ((_, run) => run());
    await exclusive(`signout.${o.url}`, async () => {
      // Not on the list: another tab ended it, or storage is blocked and this is the only try.
      if (!access && !this.read().some((v) => v.refresh === o.refresh)) return;
      let kept = o;
      try {
        let status = 401;
        if (this.now() - o.since > OWED_MAX_MS) return this.replace(o.refresh);
        if (access) status = await this.logout(o.url, access);
        if (status === 401) {
          const t = await refreshTokens(this.fetch, o.url, o.refresh);
          kept = { ...o, refresh: t.refresh };
          this.replace(o.refresh, kept);
          status = await this.logout(o.url, t.access);
        }
        if (!later(status)) this.replace(kept.refresh);
      } catch (e) {
        // A refused refresh means the sign-in is over already.
        if (e instanceof ApiError && !later(e.status)) this.replace(kept.refresh);
      }
    });
  }

  private async logout(url: string, access: string): Promise<number> {
    const res = await this.fetch(`${url}/api/v1/auth/logout`, {
      method: "POST",
      headers: { Authorization: `Bearer ${access}` },
      credentials: "omit",
      keepalive: true,
    });
    return res.status;
  }
}
