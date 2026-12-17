import { createFromSource } from "fumadocs-core/search/server";
import { source } from "@/lib/source";

export const revalidate = false;

// The build writes the Orama index to out/api/search; the search dialog
// downloads it once and searches in the browser.
export const { staticGET: GET } = createFromSource(source, { language: "english" });
