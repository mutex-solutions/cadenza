/** The list of requests, for what is in use and for all of them. */
import type { Client } from "@cadenza/app-transport";
import { keyCalls, keyServer, type KeyCall } from "./calls.ts";
import { knowRow, type KnownRow } from "./known.ts";
import { nowSeconds, type KeyParts } from "./parts.ts";
import { Watched } from "./watch.ts";

export interface KeyRequestsState {
  /** Undefined until the server answered. */
  rows?: readonly KnownRow[];
  /** The request whose Stop is on its way. */
  stopping?: string;
  /** The list couldn't be read. */
  error?: unknown;
  /** Stop didn't work. It stays until the next one. */
  failed?: unknown;
}

export class KeyRequests extends Watched<KeyRequestsState> {
  private readonly call: KeyCall;
  private account?: string;

  constructor(
    private readonly client: Pick<Client, "call" | "baseUrl">,
    private readonly tools: KeyParts,
    everyMs?: number,
  ) {
    super({}, everyMs);
    this.call = keyCalls(client);
  }

  protected async read(): Promise<Partial<KeyRequestsState>> {
    const { requests } = await this.call("key-requests");
    this.account ??= (await this.client.call("me")).owner_id;
    const now = nowSeconds();
    const rows: KnownRow[] = [];
    // One after the other: a row of a removed computer forgets the pin the next one would be read with.
    for (const row of requests) rows.push(await knowRow(this.tools, keyServer(this.client), this.account, row, now));
    return { rows };
  }

  /** Works without compared words too: it gives nothing away. */
  readonly stop = async (id: string): Promise<void> => {
    if (this.state.stopping) return;
    this.set({ stopping: id, failed: undefined });
    let failed: unknown;
    try {
      await this.call("key-stop", { params: { id } });
    } catch (e) {
      failed = e;
    }
    await this.load();
    this.set({ stopping: undefined, failed });
  };
}
