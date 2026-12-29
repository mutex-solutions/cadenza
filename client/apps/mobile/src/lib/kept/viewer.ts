// The shared viewer's script, kept from the server so an artifact opened before draws without it. Its parts (charts,
// diagrams) are kept the first time the viewer needs them, since the diagram part alone is a few megabytes. All of it
// comes from the server's own address: an answer that names another one counts as none.
import { arrivingText } from "../arrivingText";
import { homeFetch } from "../homeFetch";
import type { Disk } from "./disk";

const VIEWER = "viewer.js";
/**
 * There while every kept part came with the kept script, from the server's own address. Earlier versions of the app also
 * followed it elsewhere.
 */
const OWN = "viewer-own";
const PART = /^[a-z][a-z0-9-]{0,30}$/;
const partFile = (name: string) => `viewer-${name}.js`;

interface Options {
  disk: Disk;
  /** Where the server serves the script; its parts are next to it. */
  url: string;
  fetch?: typeof fetch;
}

const SCRIPT_IDLE = 120_000;

/**
 * The script at url. Is it the server's, or something else answering at its address (a sign-in page on hotel Wi-Fi)? It
 * may take as long as it needs while it keeps arriving.
 */
async function script(o: Options, url: string, mark: string): Promise<string | undefined> {
  const ctl = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let arrives: () => void = () => undefined;
  const idle = new Promise<never>((_, reject) => {
    arrives = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        reject(new Error("the script stopped arriving"));
        ctl.abort();
      }, SCRIPT_IDLE);
    };
  });
  const read = async () => {
    const res = await homeFetch(o.fetch)(url, { signal: ctl.signal });
    if (!res.ok || !/javascript/i.test(res.headers.get("Content-Type") ?? "")) return undefined;
    const text = await arrivingText(res, { heard: arrives });
    return text.includes(mark) ? text : undefined;
  };
  arrives();
  try {
    return await Promise.race([read(), idle]);
  } finally {
    clearTimeout(timer);
    // The rest of an answer that isn't the script is not fetched.
    ctl.abort();
  }
}

export class KeptViewer {
  private text: string | undefined;
  /** The script in use couldn't be written: the kept one is an earlier one, and the kept parts are that one's. */
  private unwritten = false;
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
    const kept = this.unwritten ? undefined : await this.o.disk.read(partFile(name)).catch(() => undefined);
    if (kept !== undefined) return kept;
    const text = await script(this.o, new URL(partFile(name), this.o.url).href, "CadenzaViewerLazy");
    if (text !== undefined && !this.unwritten) await this.o.disk.write(partFile(name), text).catch(() => undefined);
    return text;
  }

  private async ask(): Promise<void> {
    const text = await script(this.o, this.o.url, "CadenzaViewer");
    if (text === undefined) return;
    if (text !== (await this.get()) || this.unwritten) {
      // Gone until the earlier parts are: what fails before that is done again the next time.
      await this.o.disk.remove(OWN);
      this.text = text;
      this.unwritten = true;
      await this.o.disk.write(VIEWER, text);
      this.unwritten = false;
    } else if ((await this.o.disk.read(OWN).catch(() => undefined)) !== undefined) return;
    // The parts go with the script they came with: a new script gets its own parts when it needs them.
    this.parts.clear();
    const all = await this.o.disk.list();
    for (const e of all) if (e.name !== VIEWER && /^viewer-.+\.js$/.test(e.name)) await this.o.disk.remove(e.name);
    await this.o.disk.write(OWN, "1");
  }
}
