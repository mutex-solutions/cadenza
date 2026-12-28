// Markup and scripts that don't belong in a page, in each form a browser knows. Each says its name when it runs.
import type { Page } from "@playwright/test";

const says = (name: string) => `top.postMessage('ran '+'${name}','*')`;
const inFrame = (name: string) => `<script>${says(name)}</script>`;

/** Every way a piece of HTML runs a script by itself. */
const MARKUP: Record<string, string> = {
  picture: `<img src="data:," onerror="${says("picture")}">`,
  drawing: `<svg><svg onload="${says("drawing")}"></svg></svg>`,
  "picture in a drawing": `<svg><image href="data:," onerror="${says("picture in a drawing")}"/></svg>`,
  "part that opens": `<details open ontoggle="${says("part that opens")}"><summary>x</summary></details>`,
  film: `<video><source src="data:," onerror="${says("film")}"></video>`,
  "frame with its page": `<iframe srcdoc="${inFrame("frame with its page")}"></iframe>`,
  "frame with a script as address": `<iframe src="javascript:${says("frame with a script as address")}"></iframe>`,
  "frame with a page as address": `<iframe src="data:text/html,${inFrame("frame with a page as address")}"></iframe>`,
  "closed frame with a page as address": `<iframe sandbox="allow-scripts" src="data:text/html,${inFrame("closed frame with a page as address")}"></iframe>`,
  "closed frame": `<iframe sandbox="allow-scripts" srcdoc="${inFrame("closed frame")}"></iframe>`,
};

/** Scripts added as elements. */
const ADDED = ["added script", "added address"];

/** All that run in a page without rules. Only Chromium tells a drawing put in this way that it loaded. */
export const ways = (browser: string) =>
  [...Object.keys(MARKUP), ...ADDED].filter((name) => browser === "chromium" || name !== "drawing").sort();

/**
 * Leaves all of it in each of the places, one place after the other, and gives the names of what ran. Nothing is waited
 * for by the clock.
 */
export async function whatRuns(page: Page, places: string[]): Promise<Record<string, string[]>> {
  const out: Record<string, string[]> = {};
  for (const place of places) {
    await page.locator(place).first().waitFor({ state: "attached" });
    out[place] = await page
      .locator(place)
      .first()
      .evaluate(
        async (el, { markup, added }) => {
          const ran = new Set<string>();
          const hear = (e: MessageEvent) => {
            if (typeof e.data === "string" && e.data.startsWith("ran ")) ran.add(e.data.slice(4));
          };
          addEventListener("message", hear);
          const box = document.createElement("div");
          el.append(box);
          // A closed frame that is there after the others: what they had to say is said by then.
          const frameIsThere = () =>
            new Promise<void>((done) => {
              const last = document.createElement("iframe");
              last.onload = () => done();
              last.setAttribute("sandbox", "allow-scripts");
              last.srcdoc = "<p>last</p>";
              box.append(last);
            });
          for (const html of markup) {
            const one = document.createElement("div");
            box.append(one);
            one.innerHTML = html;
          }
          const say = (name: string) => `top.postMessage('ran ${name}','*')`;
          const inline = document.createElement("script");
          inline.textContent = say(added[0]!);
          const far = document.createElement("script");
          const loaded = new Promise((done) => (far.onload = far.onerror = done));
          far.src = `data:text/javascript,${encodeURIComponent(say(added[1]!))}`;
          box.append(inline, far);
          await loaded;
          for (let turn = 0; turn < 20; turn++) {
            await frameIsThere();
            await new Promise((done) => requestAnimationFrame(done));
          }
          removeEventListener("message", hear);
          box.remove();
          return [...ran].sort();
        },
        { markup: Object.values(MARKUP), added: ADDED },
      );
  }
  return out;
}
