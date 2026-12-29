// An answer as the phone's fetch gives it: it tells of each piece of its body once somebody asks it to.

type Heard = (told?: unknown) => void;

export function arriving(headers: Record<string, string> = {}) {
  const heard = new Map<string, Heard>();
  const tell = (event: string, told?: unknown) => heard.get(event)?.(told);
  const res = Object.assign(new Response(null, { headers }), {
    addListener: (event: string, l: Heard) => void heard.set(event, l),
    startStreaming: async () => null,
    text: () => Promise.reject(new Error("read whole")),
  });
  return {
    res,
    piece: (p: string | Uint8Array) => tell("didReceiveResponseData", typeof p === "string" ? new TextEncoder().encode(p) : p),
    end: () => tell("didComplete"),
    breaks: (why: string) => tell("didFailWithError", why),
  };
}
