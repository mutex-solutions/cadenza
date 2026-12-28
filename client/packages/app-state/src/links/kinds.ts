// The web addresses of a Cadenza link: /a/<id> for an artifact, /p/ for a
// public page, /s/ for a shared copy; /t/ is the v0.1 artifact address, still read.

/** What a canonical address points at. */
export type LinkKind = "artifact" | "public" | "shared";

/** Whether a word every object knows, like "constructor". None is an id, and what is kept by id would answer to it. */
export const everyObjectHas = (word: string): boolean => word in {};

/** Path prefix → kind, including the old /t/. */
export const KIND_OF_PREFIX: Record<string, LinkKind> = { a: "artifact", t: "artifact", p: "public", s: "shared" };

/** Kind → the prefix of its canonical address. */
export const PREFIX_OF_KIND: Record<LinkKind, string> = { artifact: "a", public: "p", shared: "s" };
