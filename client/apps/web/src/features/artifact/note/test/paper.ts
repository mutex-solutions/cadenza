// A stand-in for the canvas editor, for tests of the saving around it.
import type { NotePaper } from "../noteSession.ts";

const split = (text: string) => {
  const at = text.indexOf("\n");
  return at < 0 ? { title: text, body: "" } : { title: text.slice(0, at), body: text.slice(at + 1) };
};

/** An editor as the session sees it: one text whose first line is the title. */
export function paper(text = "") {
  const p = {
    value: text,
    readOnly: false,
    /** What the person types while the next version waits to come in. */
    meanwhile: undefined as string | undefined,
    text: () => split(p.value),
    apply: async (next: { title: string; body: string }, from: { title: string; body: string }) => {
      await Promise.resolve();
      if (p.meanwhile !== undefined) {
        p.value = p.meanwhile;
        p.meanwhile = undefined;
        return false;
      }
      // As the page compares: "T" and "T" with an empty line after it are the same title and text.
      const now = split(p.value);
      if (now.title !== from.title || now.body !== from.body) return false;
      p.value = `${next.title}\n${next.body}`;
      return true;
    },
    setReadOnly: (on: boolean) => {
      p.readOnly = on;
    },
  };
  return p satisfies NotePaper & Record<string, unknown>;
}
