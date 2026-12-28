import { describe, expect, it } from "vitest";
import { ASK_AGAIN, placeOfSource } from "../../lib/newPlace";
import { agentsAnswer } from "./noteAnswer";

const ONE = ["1", "2", "3", "4"];
const TWO = ["1/2", "1/4", "2/2", "2/4", "3/2", "3/4", "4/2", "4/4"];
const SAYS = { T: "Agents see titles", R: "Agents read them", V: "Varies by server" };

/**
 * Every state of the design: the servers on the phone, signed in or out, where notes are saved, and what the first page says
 * at each level, homelab's first: T agents see titles, R agents read them, V varies by server.
 */
const STATES: [state: string, servers: string, save: string, says: string][] = [
  ["one server", "homelab in", "ask", "TTTR"],
  ["one server", "homelab in", "homelab", "TTTR"],
  ["one, signed out", "homelab out", "ask", "VVVV"],
  ["one, signed out", "homelab out", "homelab", "VVVV"],
  ["one, removed", "none", "ask", "VVVV"],
  ["one, removed", "none", "homelab", "VVVV"],
  ["two servers", "homelab in, Work in", "ask", "TVTVTVVR"],
  ["two servers", "homelab in, Work in", "homelab", "TTTTTTRR"],
  ["two servers", "homelab in, Work in", "work", "TRTRTRTR"],
  ["two, homelab signed out", "homelab out, Work in", "ask", "TRTRTRTR"],
  ["two, homelab signed out", "homelab out, Work in", "homelab", "VVVVVVVV"],
  ["two, homelab signed out", "homelab out, Work in", "work", "TRTRTRTR"],
  ["two, Work signed out", "homelab in, Work out", "ask", "TTTTTTRR"],
  ["two, Work signed out", "homelab in, Work out", "homelab", "TTTTTTRR"],
  ["two, Work signed out", "homelab in, Work out", "work", "VVVVVVVV"],
  ["two, both signed out", "homelab out, Work out", "ask", "VVVVVVVV"],
  ["two, both signed out", "homelab out, Work out", "homelab", "VVVVVVVV"],
  ["two, both signed out", "homelab out, Work out", "work", "VVVVVVVV"],
  ["two, homelab removed", "Work in", "ask", "TRTRTRTR"],
  ["two, homelab removed", "Work in", "homelab", "TRTRTRTR"],
  ["two, homelab removed", "Work in", "work", "TRTRTRTR"],
  ["two, Work removed", "homelab in", "ask", "TTTTTTRR"],
  ["two, Work removed", "homelab in", "homelab", "TTTTTTRR"],
  ["two, Work removed", "homelab in", "work", "TTTTTTRR"],
  ["two, homelab removed, Work signed out", "Work out", "ask", "VVVVVVVV"],
  ["two, homelab removed, Work signed out", "Work out", "homelab", "VVVVVVVV"],
  ["two, homelab removed, Work signed out", "Work out", "work", "VVVVVVVV"],
];

const source = (id: string) => ({ id, name: id, url: `https://${id}.test`, addedAt: 0 });

describe("what the first page says of new notes that agents may see", () => {
  it.each(STATES)("%s (%s), saved to %s", (_state, servers, save, says) => {
    const there = servers === "none" ? [] : servers.split(", ").map((s) => s.toLowerCase().split(" ") as [string, string]);
    const list = there.map(([id]) => source(id));
    const conns = Object.fromEntries(there.map(([id, how]) => [id, { signedIn: how === "in" }]));
    // A source removed from the phone leaves a mark in its place.
    const saved = save === "ask" ? "" : conns[save] ? placeOfSource(save) : ASK_AGAIN;
    const levels = says.length === ONE.length ? ONE : TWO;
    const said = levels.map((level) => {
      const [homelab, work] = level.split("/");
      return agentsAnswer({ list, conns }, saved, (id) => Number(id === "work" ? work : homelab));
    });
    expect(said).toEqual([...says].map((s) => SAYS[s as keyof typeof SAYS]));
  });

  it("doesn't take another server's answer for one that hasn't said its level", () => {
    const sources = { list: [source("a"), source("b")], conns: { a: { signedIn: true }, b: { signedIn: true } } };
    expect(agentsAnswer(sources, "", (id) => (id === "a" ? 4 : undefined))).toBe(SAYS.V);
    expect(agentsAnswer(sources, placeOfSource("a"), (id) => (id === "a" ? 4 : undefined))).toBe(SAYS.R);
  });
});
