/** Test data: a server that shares artifacts themselves, in memory, as the contract says. */
import type { ArtifactSharing, FirstShare, Person, ShareLink, SharedWith } from "@cadenza/app-transport/api";
import type { Routes } from "../../../../app/test/helpers.tsx";

const DAY = 86_400_000;
/** One moment for all of them, so their order is the one they are given in. */
const MADE = Date.now();

export const person = (id: string, name: string, x: Partial<SharedWith> = {}): SharedWith => ({
  person: { id: `o_${id}`, handle: id, name, server: "c.test" },
  role: "view",
  state: "in",
  came_by: "handle",
  at: Date.now(),
  ...x,
});

export const link = (id: string, x: Partial<ShareLink> = {}): ShareLink => ({
  id,
  artifact_id: "t_1",
  role: "view",
  state: "open",
  ends_at: Date.now() + 7 * DAY,
  created_at: MADE,
  ...x,
});

export const CLEAN: FirstShare = { versions: 3, files: 0, comments: 2, pages: 0, check: { state: "clean" } };

const long: Person = { id: "o_long", handle: "long", name: "Long", server: "c.test" };
const down = { status: 503, body: { error: { kind: "unavailable", message: "Try again later." } } };

export function fakeSharing(start: Partial<ArtifactSharing> = {}, first: FirstShare = CLEAN) {
  const now: ArtifactSharing = { role: "owner", owner: long, people: [], copies: [], links: [], ...start };
  let n = 0;
  /** Answers that get lost: what was asked is done all the same. */
  const lose = { create: 0 };
  const made = new Map<string, ShareLink>();
  const at = new Map(now.links.map((l) => [l.id, `https://c.test/l/${l.id}`]));
  const find = (id: string) => now.links.find((l) => l.id === id);
  const missing = { status: 404, body: { error: { kind: "not_found", message: "no such link" } } };
  const answer = (l: ShareLink | undefined) => (l ? { body: { ...l, address: at.get(l.id) } } : missing);
  const L = "/api/v1/share-links/";
  const id = (url: string) => new URL(url, "http://x").pathname.slice(L.length).split("/")[0] ?? "";
  const routes: Routes = {
    "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "public", features: ["several-links", "give", "share"] } }),
    "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
    "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: now.copies } }),
    "GET /api/v1/people": () => ({
      body: { handle: "long", name: "Long", who_can_send: "approve", contacts: [], blocked: [], sent_to: [person("mai", "Mai").person] },
    }),
    "GET /api/v1/artifacts/t_1/sharing": () => ({ body: structuredClone(now) }),
    "GET /api/v1/artifacts/t_1/first-share": () => ({ body: first }),
    "POST /api/v1/artifacts/t_1/people": ({ body }) => {
      const { to, role } = body as { to: string; role: string };
      const given = person(to.replace("@", ""), "", { role, state: "invited" });
      now.people.push(given);
      return { body: { with: given } };
    },
    "POST /api/v1/artifacts/t_1/links": ({ body }) => {
      const { send_id, ...x } = body as { send_id: string } & Partial<ShareLink>;
      const l = made.get(send_id) ?? link(`sl_${++n}`, x);
      if (!made.has(send_id)) {
        made.set(send_id, l);
        now.links.push(l);
        at.set(l.id, `https://c.test/l/${l.id}`);
      }
      return lose.create-- > 0 ? down : answer(l);
    },
  };
  for (const l of [...now.links.map((x) => x.id), "sl_1", "sl_2"]) {
    routes[`POST ${L}${l}/address`] = () => answer(find(l));
    routes[`POST ${L}${l}/renew`] = ({ body }) => {
      if ((body as { address: string }).address === at.get(l)) at.set(l, `https://c.test/l/${l}-new`);
      const it = find(l);
      if (it?.state === "used") it.state = "open";
      return answer(it);
    };
    routes[`POST ${L}${l}`] = ({ url, body }) => {
      const it = find(id(url));
      const { on, ...x } = body as { on?: boolean } & Partial<ShareLink>;
      if (it) Object.assign(it, x, on === undefined ? {} : { state: on ? "open" : "off" });
      return it ? { body: it } : missing;
    };
    routes[`DELETE ${L}${l}`] = () => {
      now.links = now.links.filter((x) => x.id !== l);
      return {};
    };
  }
  for (const p of now.people) {
    const key = p.person?.id ?? p.link_id ?? "";
    routes[`POST /api/v1/artifacts/t_1/people/${key}`] = ({ body }) => {
      const { role, removed, renew_link } = body as { role?: string; removed?: boolean; renew_link?: boolean };
      if (!removed) return { body: { with: Object.assign(p, { role }) } };
      now.people = now.people.filter((x) => x !== p);
      const l = renew_link ? find(p.link_id ?? "") : undefined;
      if (!l) return { body: {} };
      l.state = "open";
      at.set(l.id, `https://c.test/l/${l.id}-new`);
      return { body: { link: { ...l, address: at.get(l.id) } } };
    };
  }
  return { routes, now, lose };
}
