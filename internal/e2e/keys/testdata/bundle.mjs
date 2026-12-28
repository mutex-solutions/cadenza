// Puts the owner's browser of the tests (apps/web, features/keys/test/device.ts) into one file Node can run.
// Usage, in client/apps/web: node bundle.mjs <folder for the result>
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";

const vite = await import(
  pathToFileURL(createRequire(`${process.cwd()}/package.json`).resolve("vite"))
    .href
);
await vite.build({
  configFile: false,
  logLevel: "error",
  publicDir: false,
  ssr: { noExternal: true },
  build: {
    ssr: "src/features/keys/test/device.ts",
    outDir: process.argv[2],
    emptyOutDir: false,
    minify: false,
  },
});
