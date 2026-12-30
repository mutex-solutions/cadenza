// Attach only to the disposable browser created by the Go test.
import {dirname} from "node:path";
import {createRequire} from "node:module";
import {fileURLToPath} from "node:url";
import {createInterface} from "node:readline";
const web = createRequire(new URL("../../../../client/apps/web/package.json", import.meta.url));
const e2e = createRequire(new URL("../../../../client/e2e/package.json", import.meta.url));
const {chromium} = e2e("@playwright/test");
const {build} = await import(web.resolve("vite"));
const bundle = await build({
  configFile: false, logLevel: "silent", publicDir: false,
  resolve: {alias: {"react-dom/client":web.resolve("react-dom/client"),react:dirname(web.resolve("react"))}},
  define: {"process.env.NODE_ENV":JSON.stringify("production")},
  build: {write:false,lib:{entry:fileURLToPath(new URL("signin.jsx",import.meta.url)),formats:["iife"],name:"SignIn"}}
});
const {output} = Array.isArray(bundle) ? bundle[0] : bundle;
const browser = await chromium.connectOverCDP("http://127.0.0.1:"+process.argv[2]);
const ctx = browser.contexts()[0];
const [page] = ctx.pages();
const lines = createInterface({input:process.stdin})[Symbol.asyncIterator]();
const ready = async (selector) => {
  await page.locator(selector).waitFor({state:"attached",timeout:3000});
  console.log("ready");
};
try {
  await page.addScriptTag({content:output[0].code});
  await ready("#password");
  await lines.next();
  const other = await ctx.newPage();
  await other.goto(page.url());
  await other.bringToFront();
  console.log("second");
  await ready("#otp");
  await ready("#done");
  if (await other.locator("input").inputValue() !== "") throw Error("wrong tab");
  await other.close();
} finally { await browser.close(); }
