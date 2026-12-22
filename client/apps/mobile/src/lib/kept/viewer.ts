// The shared viewer's script, kept from the server so an artifact opened before draws without it. Its parts (charts,
// diagrams) are kept the first time the viewer needs them, since the diagram part alone is a few megabytes.
import type { Disk } from "./disk";

const VIEWER = "viewer.js";
const PART = /^[a-z][a-z0-9-]{0,30}$/;
const partFile = (name: string) => `viewer-${name}.js`;

interface Options {
  disk: Disk;
  /** Where the server serves the script; its parts are next to it. */
  url: string;
  fetch: (url: string) => Promise<Response>;
}

/** Is this the server's script, or something else answering at its address (a sign-in page on hotel Wi-Fi)? */
async function script(res: Response, mark: string): Promise<string | undefined> {
  const text = res.ok ? await res.text() : "";
  return /javascript/i.test(res.headers.get("Content-Type") ?? "") && text.includes(mark) ? text : undefined;
}

export class KeptViewer {
  private text: string | undefined;
  private asking: Promise<void> | undefined;
  /** The parts being read or fetched right now. */
  private parts = new Map<string, Promise<string | undefined>>();

  constructor(private readonly o: Options) {}

  /** The kept script; undefined until the server has given one. */
  async get(): Promise<string | undefined> {
    this.text ??= await this.o.disk.read(VIEWER).catch(() => undefined);
    return this.text;
  }

  /** Asks the server for its script and keeps it when it changed. What is kept stays when the server can't give one. */
  refresh(): Promise<void> {
    this.asking ??= this.ask()
      .catch(() => undefined)
      .finally(() => (this.asking = undefined));
    return this.asking;
  }

  /** A part of the viewer, e.g. "chart": the kept copy, else the server's, kept for next time. */
  part(name: string): Promise<string | undefined> {
    if (!PART.test(name)) return Promise.resolve(undefined);
    let p = this.parts.get(name);
    if (!p) {
      // Shared only by callers asking together: a part is megabytes, too much to hold on to once it is given.
      const load = this.loadPart(name)
        .catch(() => undefined)
        .finally(() => this.parts.get(name) === load && this.parts.delete(name));
      this.parts.set(name, (p = load));
    }
    return p;
  }

  private async loadPart(name: string): Promise<string | undefined> {
    const kept = await this.o.disk.read(partFile(name)).catch(() => undefined);
    if (kept !== undefined) return kept;
    const text = await script(await this.o.fetch(new URL(partFile(name), this.o.url).href), "CadenzaViewerLazy");
    if (text !== undefined) await this.o.disk.write(partFile(name), text).catch(() => undefined);
    return text;
  }

  private async ask(): Promise<void> {
    const text = await script(await this.o.fetch(this.o.url), "CadenzaViewer");
    if (text === undefined || text === (await this.get())) return;
    this.text = text;
    await this.o.disk.write(VIEWER, text);
    // The parts go with the script they came with: a new script gets its own parts when it needs them.
    this.parts.clear();
    const all = await this.o.disk.list().catch(() => []);
    for (const e of all) if (e.name !== VIEWER && /^viewer-.+\.js$/.test(e.name)) await this.o.disk.remove(e.name);
  }
}
