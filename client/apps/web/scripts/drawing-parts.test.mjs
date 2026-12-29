// @vitest-environment node
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, expect, it } from "vitest";
import { drawingParts } from "./drawing-parts.mjs";

// Long enough for a part of its own.
const long = (name) => `var ${name}="${"x".repeat(100_000)}";`;
const CODE = `import{basename as b}from"node:path";import{two}from"./own.js";
var{sep:s,...rest}={sep:b("/a/one"),two},[t=3]=[];${long("fill0")}
class Box{static made=later("box");constructor(){this.t=t}}
function later(x){return x+s}
${long("fill1")}
if(s)try{var inside=s;s+=inside}catch{}
let n=0;const count=()=>++n;count();
${long("fill2")}
var last=[new Box().t,Box.made,rest.two,s,n,count.name].join();
export{last as z,later as y};`;

const dir = mkdtempSync(join(tmpdir(), "drawing-parts-"));
afterAll(() => rmSync(dir, { recursive: true }));

function split(code) {
  const chunk = { type: "chunk", name: "drawing", fileName: "assets/drawing-x.js", code };
  const files = {};
  drawingParts().generateBundle.handler.call({ emitFile: (f) => (files[f.fileName] = f.source) }, {}, { chunk });
  return { ...files, [chunk.fileName]: chunk.code };
}

it("gives the same editor whichever of its files a browser asks for first", () => {
  const files = split(CODE);
  mkdirSync(join(dir, "assets"));
  for (const [name, source] of Object.entries(files)) writeFileSync(join(dir, name), source);
  writeFileSync(join(dir, "package.json"), '{"type":"module"}');
  // A file of the build that the editor imports, and that nothing has run before it.
  writeFileSync(join(dir, "assets/own.js"), "export const two=2;");
  const parts = Object.keys(files).map((f) => f.slice("assets/".length));
  expect(parts).toEqual(["drawing0-x.js", "drawing1-x.js", "drawing2-x.js", "drawingLinks-x.js", "drawing-x.js"]);
  const open = `for(const f of process.argv.slice(1))await import("./assets/"+f);
    const m=await import("./assets/drawing-x.js");console.log(m.z,m.y("!"))`;
  for (const first of parts) {
    const said = execFileSync(process.execPath, ["--input-type=module", "-e", open, first], { cwd: dir, encoding: "utf8" });
    expect(said.trim(), first).toBe("3,boxone,2,oneone,1,count !oneone");
  }
});

it("stops the build when a variable declared inside a statement is used outside it", () => {
  expect(() => split("for(var i=0;i<3;i++);var z=i;export{z};")).toThrow("i is declared inside a statement");
});
