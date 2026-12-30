// Anybody can call themselves anything. Where several people are named, the @handle stands beside a name that two of them
// have, or that reads as something this app says itself.
import type { Author } from "@cadenza/app-transport/api";

type Named = Pick<Author, "handle" | "name" | "agent">;

const SOMEONE = "Someone";
/** What the app calls you, somebody without a name, and what the server does. */
const OURS = new Set(["you", "someone", "the server", "keep up to date"]);

/** Cyrillic and Greek letters drawn as Latin ones, each beside the one it looks like. */
const TWINS = new Map(
  "аa еe оo рp сc уy хx іi јj ѕs һh ԁd ԛq ԝw кk мm тt нh вb αa βb εe ηh ιi κk μm νv οo ρp τt υu χx ζz Υy Νn Ηh ıi ɑa ɡg"
    .split(" ")
    .map((pair) => [pair.slice(0, 1), pair.slice(1)] as const),
);

/** A name as the eye takes it: without what shows nothing, in one form for letters that look the same. */
function look(name: string): string {
  const seen = name.replace(/[\p{Cf}\p{Default_Ignorable_Code_Point}\u2800]+/gu, "").normalize("NFKC");
  const letters = Array.from(seen, (c) => TWINS.get(c) ?? TWINS.get(c.toLowerCase()) ?? c.toLowerCase());
  return letters.join("").replace(/\s+/g, " ").trim();
}

/** Whether a name could be read as you, the server, somebody's agent, or another person's @handle. */
function claims({ name, handle }: Named): boolean {
  const read = look(name);
  const own = `@${look(handle)}`;
  // How the server names somebody's agent: it says whose.
  if (read.endsWith(handle ? `, agent of ${own}` : ", agent of an invited person")) return false;
  if (OURS.has(read) || /(^|\s)(your|\S+['’]s) agent\b|\bagent of\b/.test(read)) return true;
  return read !== own && /(^|[^\p{L}\p{N}])@/u.test(read);
}

/** Names people beside each other: count everybody first, each with what tells their account from the others. */
export function tellApart(): { count: (p: Named, id: string) => void; say: (p: Named) => string } {
  const accounts = new Map<string, Set<string>>();
  return {
    count(p, id) {
      const key = look(p.name);
      accounts.set(key, (accounts.get(key) ?? new Set()).add(id));
    },
    say(p) {
      const key = look(p.name);
      const unnamed = p.agent ? "Agent" : SOMEONE;
      if (!key) return p.handle ? `@${p.handle}` : unnamed;
      const name = p.name.trim();
      const claim = claims(p);
      if (!p.handle) return claim ? unnamed : name;
      return claim || (accounts.get(key)?.size ?? 0) > 1 ? `${name} (@${p.handle})` : name;
    },
  };
}
