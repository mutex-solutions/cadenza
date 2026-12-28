// Runs the owner's browser: one line of JSON in for each thing the person does, one line out with what they see.
// Usage: node device.mjs <bundle> <file that is the browser's storage>, with CADENZA_URL and CADENZA_TOKEN.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { createInterface } from "node:readline";
import { pathToFileURL } from "node:url";

const [, , bundle, file] = process.argv;
const kept = existsSync(file) ? JSON.parse(readFileSync(file, "utf8")) : {};
const keep = () => writeFileSync(file, JSON.stringify(kept));
const localStorage = {
  getItem: (name) => (Object.hasOwn(kept, name) ? kept[name] : null),
  setItem: (name, value) => {
    kept[name] = String(value);
    keep();
  },
  removeItem: (name) => {
    delete kept[name];
    keep();
  },
};
Object.defineProperty(globalThis, "localStorage", {
  value: localStorage,
  configurable: true,
});
keep();

const { openDevice } = await import(pathToFileURL(bundle).href);
const device = openDevice(process.env.CADENZA_URL, process.env.CADENZA_TOKEN);
for await (const line of createInterface({ input: process.stdin })) {
  const { does, ...what } = JSON.parse(line);
  const answer = await device[does](what).catch((e) => ({
    failed: String(e?.message ?? e),
    kind: e?.kind,
  }));
  process.stdout.write(`${JSON.stringify(answer)}\n`);
}
