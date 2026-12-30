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

const LATIN = "a-zA-Z\\u00c0-\\u024f";
const OTHER = "\\u0370-\\u058f\\u13a0-\\u13ff\\u1f00-\\u1fff\\uab70-\\uabbf";
/** A word of Latin letters with Cyrillic, Greek, Armenian or Cherokee ones in it: more of them look alike than TWINS has. */
const MIXED = new RegExp(`[${LATIN}]\\S*[${OTHER}]|[${OTHER}]\\S*[${LATIN}]`);

/** Whether a name could be read as you, the server, somebody's agent, or another person's @handle. */
function claims({ name, handle }: Named): boolean {
  if (MIXED.test(name.normalize("NFKC"))) return true;
  const own = `@${look(handle)}`;
  // How the server names somebody's agent: it says whose. What stands before that is the agent's own choice.
  const whose = handle ? `, agent of ${own}` : ", agent of an invited person";
  const all = look(name);
  const read = all.endsWith(whose) ? all.slice(0, -whose.length) : all;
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
