// The time on the servers. A device's own clock can be minutes or days off, so a moment a server names is compared with
// that server's time: every answer says it, and from there a clock counts that nobody sets.

/** Below this the device's clock is right enough: an answer takes its time to arrive. */
const RIGHT_MS = 60_000;

let slept = 0;
let last = { steady: performance.now(), wall: Date.now() };

/**
 * Milliseconds from some start, for waits and for what lasts a while. It never goes back. The device's own steady clock
 * can stand still while it sleeps, so a jump forward of the other clock counts too: rather over too early than used too long.
 */
export function steadyNow(): number {
  const now = { steady: performance.now(), wall: Date.now() };
  const jump = now.wall - last.wall - (now.steady - last.steady);
  if (jump > 1000) slept += jump;
  last = now;
  return now.steady + slept;
}

/** The time of each server heard from, by address, less steadyNow(). */
const heard = new Map<string, number>();

/** Notes the time a server's answer was sent. A web app on another origin can't read it from a server before 0.3.23. */
export function hearServer(server: string, res: Pick<Response, "headers">): void {
  const at = Date.parse(res.headers?.get("Date") ?? "");
  if (at) heard.set(server, at - steadyNow());
}

/**
 * How far a server is ahead of this device's clock, 0 while that is right. Without a server, or with one that never said
 * its time, the one that differs least counts: a clock some server agrees with is not the wrong one.
 */
export function clockError(server?: string): number {
  const own = server === undefined ? undefined : heard.get(server);
  const device = Date.now();
  let error = Infinity;
  for (const ahead of own === undefined ? heard.values() : [own]) {
    const by = ahead + steadyNow() - device;
    if (Math.abs(by) < Math.abs(error)) error = by;
  }
  return error === Infinity || Math.abs(error) < RIGHT_MS ? 0 : Math.round(error);
}

/** The time on the server, to compare with a moment it named. */
export const serverNow = (server?: string): number => Date.now() + clockError(server);

/** How many milliseconds something still lasts, just after the answer about it. Servers before 0.3.23 say only until when. */
export const leftOf = (a: { expires: number; expires_in?: number }, server?: string): number =>
  a.expires_in === undefined ? a.expires - serverNow(server) : a.expires_in * 1000;
