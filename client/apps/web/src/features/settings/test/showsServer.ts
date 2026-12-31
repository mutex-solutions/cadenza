// The server behind Settings → Notifications: what notifications show, numbered with each choice of it.
import { screen } from "@testing-library/react";
import type { NotificationSettings, NotificationSettingsChange } from "@cadenza/app-transport/api";
import { makeServices } from "../../../app/test/helpers.tsx";
import { settingsRoutes } from "./fixtures.ts";

const ORDER = ["nothing", "who", "everything"];

/** A server with numbered choices, as the real one takes and refuses them. */
export function aServer(shows: string) {
  const at = {
    now: {
      question: true,
      review: true,
      request: true,
      publish: true,
      shows,
      shows_rev: 5,
      private_titles: shows !== "everything",
      quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
    } as NotificationSettings,
    sent: [] as (NotificationSettingsChange & { keepalive?: boolean })[],
    /** What becomes of the next requests, in turn; without one a request is simply taken. */
    next: [] as ((take: () => object) => object | Promise<object>)[],
    take(c: NotificationSettingsChange): { status?: number; body: unknown } {
      const more = ORDER.indexOf(c.shows ?? "") > ORDER.indexOf(at.now.shows ?? "");
      if (more && c.shows_rev !== undefined && c.shows_rev !== at.now.shows_rev)
        return { status: 409, body: { error: { kind: "conflict", message: "changed", reason: "stale", notifications: at.now } } };
      at.now = { ...at.now, shows: c.shows, private_titles: c.shows !== "everything", shows_rev: (at.now.shows_rev ?? 0) + 1 };
      return { body: at.now };
    },
  };
  return at;
}
export type Server = ReturnType<typeof aServer>;

export function services(server: Server) {
  return makeServices(
    settingsRoutes({
      "GET /api/v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }),
      "GET /api/v1/notifications/settings": () => ({ body: server.now }),
      "POST /api/v1/notifications/settings/change": (req) => {
        const c = req.body as NotificationSettingsChange;
        server.sent.push(c);
        const take = () => server.take(c);
        return (server.next.shift() ?? ((f) => f()))(take) as { body: unknown };
      },
    }),
  ).services;
}

export const radio = (name: string) => screen.getByRole<HTMLInputElement>("radio", { name: new RegExp(`^${name}`) });
