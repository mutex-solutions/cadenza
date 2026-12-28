// The sign for who can read an artifact, and the words it goes by. Apart from access.ts, as every row of the library shows it.

export const TITLE_ONLY = "Agents see the title";
/** Unpublished: no agent reads it or sees its title, whatever is allowed once it is published again. */
export const NO_AGENT = "Hidden from agents";
export const ONLY_YOU = "Only you";
export const ALL_AGENTS = "All my agents";

/** The sign beside who can read it, told apart by its shape: a person for only you, a person with an agent once agents are allowed. */
export interface AccessSign {
  icon: "me" | "agents";
  /** What the sign says to who can't see it, where the words beside it don't speak of agents: "Access level", "macbook". */
  name?: string;
}

/** The sign for the words of accessLabel, ruleLabel or accessLine, so that the two can't disagree. */
export function accessSign(words: string): AccessSign {
  if (words.startsWith(ONLY_YOU) || words.startsWith(NO_AGENT)) return { icon: "me" };
  return { icon: "agents", ...(!/agent/i.test(words) && { name: "Agents allowed" }) };
}
