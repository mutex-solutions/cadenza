// Writes src/theme/tokens.gen.css from @cadenza/tokens (ADR-0008: one token
// source). Run `pnpm gen:tokens` after changing a scheme or font pair; a test
// fails while the file is out of date.
import { writeFileSync } from "node:fs";
import { themeCss } from "@cadenza/tokens";

const out = new URL("../src/theme/tokens.gen.css", import.meta.url);
writeFileSync(out, themeCss());
console.log(`wrote ${out.pathname}`);
