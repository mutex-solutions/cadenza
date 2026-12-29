// @vitest-environment node
import { expect, it } from "vitest";
import { loadAgain } from "./load-again.mjs";

const chunk = (name, code, imports = [], exports = []) => ({
  type: "chunk",
  fileName: `assets/${name}`,
  code,
  imports: imports.map((i) => `assets/${i}`),
  exports,
});

it("sends later files through loadLater, and shared ones by a file that only passes them on", () => {
  const files = [
    chunk("app.js", 'a(()=>import("./Page.js"));b(()=>import(`./shared.js`));import("./elsewhere.js")'),
    chunk("Page.js", "", ["shared.js", "both.js"]),
    chunk("shared.js", "", [], ["x"]),
    chunk("both.js", 'import("./both.js")', [], ["default", "x"]),
  ];
  const bundle = Object.fromEntries(files.map((f) => [f.fileName, f]));
  const made = {};
  loadAgain().generateBundle.handler.call({ emitFile: (f) => (made[f.fileName] = f.source) }, {}, bundle);
  expect(files[0].code).toBe(
    'a(()=>cadenzaLoad("Page.js",f=>import("./"+f)));b(()=>cadenzaLoad("shared.js",f=>import("./"+f),"again-shared.js"));import("./elsewhere.js")',
  );
  expect(made).toEqual({
    "assets/again-shared.js": 'export*from"./shared.js";',
    "assets/again-both.js": 'export*from"./both.js";export{default}from"./both.js";',
  });
});
