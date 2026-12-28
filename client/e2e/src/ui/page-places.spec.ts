// The places in an agent's web page (#tab), in the browsers that say so differently: the page goes there and stays.
import { expect, test } from "@playwright/test";
import { countLoads, toPlace } from "./frame-loads.ts";
import { Host, LIGHT } from "./web-page-host.ts";

const HTML = `<!doctype html><style>section{display:none}section:target{display:block}</style><a href="#one">One</a> <a href="#two">Two</a>
<section id="one">First</section><section id="two">Second</section>`;

for (const kind of ["web", "public"] as const)
  test(`${kind}: a tapped tab opens and the page stays`, async ({ page, browserName }) => {
    await page.clock.install();
    await countLoads(page);
    const host = new Host(page, kind);
    host.extra["tabs.html"] = HTML;
    await host.open(["tabs"], LIGHT);
    const web = page.frameLocator(".cz-page iframe");
    for (const [link, words] of [
      ["One", "First"],
      ["Two", "Second"],
      ["One", "First"],
    ] as const) {
      await toPlace(page.mainFrame(), browserName, () => web.getByRole("link", { name: link }).click());
      await expect(web.getByText(words)).toBeVisible();
      await page.clock.runFor(6000);
    }
    await expect(web.getByText("First")).toBeVisible();
  });
