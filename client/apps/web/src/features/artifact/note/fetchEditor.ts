import { useEffect } from "react";
import { savesData } from "../../../app/savesData.ts";
import { quietly } from "../../../app/staleChunks.ts";
import { loadEditor } from "./loadEditor.ts";

const all = () => Promise.all([import("./EditScreen.tsx"), import("./NotePage.tsx"), loadEditor()]);

/** Fetches what writing a note needs, while somebody still reads it or has the + menu open. Opening it asks again for what is missing. */
export function useEditorAhead(soon: boolean): void {
  useEffect(() => {
    if (soon && !savesData()) void quietly(all).catch(() => undefined);
  }, [soon]);
}
