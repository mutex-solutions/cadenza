/** The live stream as the browser gives it: it reports errors and is closed by whoever listens. */
export class Stream {
  listeners = new Map<string, ((m: { data: string }) => void)[]>();
  onerror: (() => void) | null = null;
  readyState = 0;
  addEventListener(type: string, fn: (m: { data: string }) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }
  emit(type: string, data: object = {}) {
    for (const fn of this.listeners.get(type) ?? []) fn({ data: JSON.stringify(data) });
  }
  close() {
    this.readyState = 2;
  }
}
