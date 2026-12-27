// What somebody filled in and has not saved, by source and sign-in like every unsent word (app/unsentStore.ts).
import { words } from "../../app/unsentStore.ts";
import { markOf, signInAt } from "../../app/unsentWords.ts";
import { fitting, type Field, type Values } from "./fields.ts";

export interface Kept {
  values: Values;
  title?: string;
  /** The id a new page is asked for under: sent again with the same words, it finds the page the first try made. */
  retry?: string;
  /** The part as it stood when somebody began to correct it. */
  was?: string;
}

const blank = (v: unknown): boolean =>
  v === undefined || v === null || v === "" || v === false || (typeof v === "object" && Object.values(v).every(blank));

export function keptForm(source: string, key: string) {
  const mark = markOf(source);
  // What this form found or kept last. Another tab with the same form can have put its own words there since.
  let own = words.read(source, "form", key);
  const clear = () => {
    if (markOf(source) === mark && words.read(source, "form", key) === own) words.drop(source, "form", key);
  };
  return {
    clear,
    read(fields: Field[]): Kept | undefined {
      const text = (own = words.read(source, "form", key));
      if (!text) return undefined;
      const form = JSON.parse(text) as Kept;
      return { ...form, values: fitting(fields, form.values) };
    },
    /** A new form with nothing in it is not kept; one that corrects something is, also when it was emptied. */
    keep(form: Kept) {
      if (form.was === undefined && blank([form.values, form.title])) clear();
      else if (markOf(source) === mark) {
        const text = JSON.stringify(form);
        if (words.keep(source, "form", key, text, signInAt(mark))) own = text;
      }
    },
  };
}
