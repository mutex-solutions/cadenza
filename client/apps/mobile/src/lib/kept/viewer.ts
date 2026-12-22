// The shared viewer's script, kept from the server so an artifact opened before draws without it.
import type { Disk } from "./disk";

const VIEWER = "viewer.js";

interface Options {
  disk: Disk;
  /** Where the server serves the script. */
  url: string;
  fetch: (url: string) => Promise<Response>;
}

export class KeptViewer {
  private text: string | undefined;
  private asking: Promise<void> | undefined;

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

  private async ask(): Promise<void> {
    const res = await this.o.fetch(this.o.url);
    const text = res.ok ? await res.text() : "";
    // Anything else that answers at this address (a sign-in page on hotel Wi-Fi) is not the viewer.
    if (!/javascript/i.test(res.headers.get("Content-Type") ?? "") || !text.includes("CadenzaViewer")) return;
    if (text === (await this.get())) return;
    this.text = text;
    await this.o.disk.write(VIEWER, text);
  }
}
