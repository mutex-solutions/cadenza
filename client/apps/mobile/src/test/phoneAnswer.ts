/**
 * An answer as the phone's fetch gives it: its bytes come in parts, each told to who listens. Node's answers have only a
 * web stream, which the app leaves out. told: how many parts were given out.
 */
export function phoneAnswer(parts: string[], init: ResponseInit = {}): Response & { told: () => number } {
  const hears = new Map<string, (what?: unknown) => void>();
  let told = 0;
  return Object.assign(new Response(parts.join(""), init), {
    told: () => told,
    addListener(event: string, hear: (what?: unknown) => void) {
      hears.set(event, hear);
      return { remove: () => void hears.delete(event) };
    },
    async startStreaming() {
      // A short answer is here before anybody asks for it.
      if (parts.length === 1) return new TextEncoder().encode(parts[told++]);
      void (async () => {
        for (const part of parts) {
          const hear = hears.get("didReceiveResponseData");
          if (!hear) return;
          told++;
          hear(new TextEncoder().encode(part));
          await Promise.resolve();
        }
        hears.get("didComplete")?.();
      })();
      return null;
    },
  });
}
