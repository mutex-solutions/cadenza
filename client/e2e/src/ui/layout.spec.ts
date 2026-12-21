// Isolated browser fixtures exercise the layout checks without the server or network.
import { expect, test } from "@playwright/test";
import { layoutProblems } from "./layout.ts";

test.use({ viewport: { width: 412, height: 915 } });

for (const [problem, html] of [
  ["horizontal overflow", '<main style="width:500px">Too wide</main>'],
  ["viewport edge", '<div style="position:absolute;left:0">vm2</div>'],
  ["card edge", '<section class="cz-ask" style="margin-left:20px;border:1px solid">Question</section>'],
  ["overlap", '<p>One</p><p style="margin-top:-32px">Two</p>'],
  ["list markers", '<ul style="padding:0"><li>Copy</li></ul>'],
  ["indent", '<ul style="list-style:none"><li>Copy</li></ul>'],
  ["wrapped button", '<button style="width:60px"><span>Copy</span> link</button>'],
] as const) {
  test(`detects ${problem}`, async ({ page }) => {
    await page.setContent(html);
    expect(await page.evaluate(layoutProblems)).toContainEqual(expect.stringContaining(problem));
  });
}

test("allows adjacent text, clipped labels, authored lists and hidden backgrounds", async ({ page }) => {
  await page.setContent(`
    <div style="width:800px" hidden>Hidden</div>
    <div style="position:absolute;left:0">Behind the dialog</div>
    <div role="dialog" style="padding:12px">
      <section class="cz-ask" style="padding:8px">A <strong>question</strong></section>
      <span style="display:inline-block;overflow:hidden;width:32px;white-space:nowrap;text-overflow:ellipsis">Long title</span>
      <button><span aria-hidden="true" style="display:block">ME</span>Owner<small style="display:block">Signed in</small></button>
      <button>Member<small style="display:block">Joined today</small><span class="adm-tag">Disabled</span></button>
      <ul style="list-style:none;padding:0"><li>Copy</li></ul>
      <div class="cz-body"><ol><li>Step one</li></ol></div>
    </div>`);
  expect(await page.evaluate(layoutProblems)).toEqual([]);
});
