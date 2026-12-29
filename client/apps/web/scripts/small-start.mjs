// public/start.js runs before everything else, so it is part of the first load of every page. Vite copies it as it is
// written; here the build makes it as small as the app's own files.
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { minify } from "vite";

/** @returns {import("vite").Plugin} */
export function smallStart() {
  return {
    name: "small-start",
    apply: "build",
    async writeBundle({ dir }) {
      const file = join(dir, "start.js");
      const { code, errors } = await minify("start.js", await readFile(file, "utf8"), {
        // No syntax newer than what is written: the oldest browsers run this file, too.
        compress: { target: "es2020" },
        mangle: true,
      });
      if (errors.length || !code) throw new Error(`start.js can't be made smaller: ${errors.map((e) => e.message).join("; ")}`);
      await writeFile(file, code);
    },
  };
}
