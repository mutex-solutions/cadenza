import { jest } from "@jest/globals";

/**
 * A network where every answer names another address. Told not to go on by itself, it hands that answer back; left to
 * itself it goes there. Gives the requests that went on with a key or with something to say.
 */
export function networkThatSendsOn(): string[] {
  const went: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
    if (init?.redirect === "manual") return new Response(null, { status: 307, headers: { location: "https://other.example/x" } });
    if (init?.body || new Headers(init?.headers).has("Authorization")) went.push(String(url));
    return Response.json({});
  });
  return went;
}
