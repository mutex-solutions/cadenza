// What somebody filled in and has not saved, by source and sign-in like every unsent word (app/unsentStore.ts).
import { words } from "../../app/unsentStore.ts";
import { markOf, signInAt } from "../../app/unsentWords.ts";
import { fitting, type Field, type Values } from "./fields.ts";

export interface Kept {
  values: Values;
  title?: string;
  /** The part as it stood when somebody began to correct it. */
  was?: string;
}

const blank = (v: unknown): boolean =>
  v === undefined || v === null || v === "" || v === false || (typeof v === "object" && Object.values(v).every(blank));

export function keptForm(source: string, key: string) {
  const mark = markOf(source);
  const clear = () => {
    if (markOf(source) === mark) words.drop(source, "form", key);
  };
  return {
    clear,
    read(fields: Field[]): Kept | undefined {
      const text = words.read(source, "form", key);
      if (!text) return undefined;
      const form = JSON.parse(text) as Kept;
      return { ...form, values: fitting(fields, form.values) };
    },
    /** A new form with nothing in it is not kept; one that corrects something is, also when it was emptied. */
    keep(form: Kept) {
      if (form.was === undefined && blank([form.values, form.title])) clear();
      else if (markOf(source) === mark) words.keep(source, "form", key, JSON.stringify(form), signInAt(mark));
    },
  };
}
