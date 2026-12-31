import { PlainError } from "./apiError.ts";
/** Stores a file and tells how much of it is up: fetch can't say. React Native's network code has the same class. */
export interface PutAnswer {
  body?: Response["body"];
  ok: boolean;
  status: number;
  /** What the store said. */
  text: () => Promise<string>;
}

export function xhrPut(
  to: { url: string; method?: string; headers?: Record<string, string> },
  data: Blob,
  how: { signal: AbortSignal; onBytes: (sent: number) => void },
): Promise<PutAnswer> {
  return new Promise((resolve, reject) => {
    const x = new XMLHttpRequest();
    const stop = () => x.abort();
    const end = (done: () => void) => () => {
      how.signal.removeEventListener("abort", stop);
      done();
    };
    x.upload.onprogress = (e) => how.onBytes(e.loaded);
    x.onload = end(() => resolve({ ok: x.status >= 200 && x.status < 300, status: x.status, text: async () => x.responseText }));
    x.onerror = x.onabort = end(() => reject(new PlainError("The file didn't upload.")));
    x.open(to.method || "PUT", to.url);
    for (const [name, value] of Object.entries(to.headers ?? {})) x.setRequestHeader(name, value);
    if (how.signal.aborted) return void end(() => reject(new PlainError("Stopped.")))();
    how.signal.addEventListener("abort", stop);
    x.send(data);
  });
}
