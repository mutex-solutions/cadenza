// The web addresses of a Cadenza link (R47): /a/<id> for an artifact, /p/ for a
// public page, /s/ for a shared copy; /t/ is the v0.1 artifact address, still read.

/** What a canonical address points at. */
export type LinkKind = "artifact" | "public" | "shared";

/** Path prefix → kind, including the old /t/. */
export const KIND_OF_PREFIX: Record<string, LinkKind> = { a: "artifact", t: "artifact", p: "public", s: "shared" };

/** Kind → the prefix of its canonical address. */
export const PREFIX_OF_KIND: Record<LinkKind, string> = { artifact: "a", public: "p", shared: "s" };
