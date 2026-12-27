// What a sign-out on this device would delete: answers, comments and canvas text that were written and not sent. Both
// apps count it here and ask with these words.
import { parseComments } from "../questions/queue.ts";
import { written, type Words } from "./unsent.ts";

/** How much waits on a device. */
interface Waiting {
  answers: number;
  comments: number;
  canvases: number;
  /** Only the web app draws. */
  drawings?: number;
  /** Templates and blocks filled in and not saved. */
  forms?: number;
}

type Doing = "Signing out" | "Removing it" | "Deleting your account";

const KIND = /\.(comments?|spots|send|edit|form)$/;

/**
 * Counts words by the key they are kept under (wordsKey). A key may come twice, as the page and as the device has it, and
 * counts once. A send whose outcome isn't known and a half changed comment repeat words kept elsewhere.
 */
export function countWaiting(kept: readonly (readonly [key: string, words: Words])[], canvases: number): Waiting {
  const answers = new Set<string>();
  const comments = new Set<string>();
  const forms = new Set<string>();
  for (const [key, words] of kept) {
    const kind = KIND.exec(key)?.[1];
    if (kind === "form") forms.add(key);
    else if (kind === "comments" || kind === "spots") {
      for (const c of parseComments(words.list)) if (c.text.trim() || c.files?.length) comments.add(`${key}/${c.id}`);
    } else if (kind === "send" || kind === "edit" || !written(words)) continue;
    else if (kind === "comment") comments.add(key);
    else answers.add(key);
  }
  return { answers: answers.size, comments: comments.size, canvases, ...(forms.size && { forms: forms.size }) };
}

const several = (n: number, one: string, many: string) => (n ? [`${n} ${n === 1 ? one : many}`] : []);

/** The questions before what waits is deleted. lost is empty when nothing waits: then there is nothing to ask. */
export const leavingWords = {
  confirm: "Delete and sign out",
  stay: "Stay signed in",
  changed: "The unsent items changed while this was open. Check them again before you continue.",
  lost({ answers, comments, canvases, drawings = 0, forms = 0 }: Waiting, doing: Doing, device: "browser" | "phone"): string {
    const parts = [
      ...several(answers, "answer", "answers"),
      ...several(comments, "comment", "comments"),
      ...several(canvases, "note", "notes").map((c) => `text in ${c}`),
      ...several(drawings, "drawing", "drawings"),
      ...several(forms, "filled-in form", "filled-in forms"),
    ];
    if (!parts.length) return "";
    const last = parts.pop();
    const list = parts.length ? `${parts.join(", ")} and ${last}` : last;
    const them = answers + comments + canvases + drawings + forms === 1 ? "it" : "them";
    return `Not sent yet: ${list}. ${doing} deletes ${them} from this ${device}.`;
  },
} as const;
