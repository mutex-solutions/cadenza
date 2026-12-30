// Isolated browser fixtures exercise the layout checks without the server or network.
import { expect, type Page, test } from "@playwright/test";
import { controlProblems, layoutProblems } from "./layout.ts";

test.use({ viewport: { width: 412, height: 915 } });

// The app's own reset: a button with nothing else on it is bare text.
const problems = async (page: Page) => [...(await page.evaluate(layoutProblems)), ...(await page.evaluate(controlProblems))];

const reset = "<style>button, input { font: inherit } button { background: none; border: 0; padding: 0 }</style>";

for (const [problem, html] of [
  [
    "no gap below the sign-in form",
    `<div class="auth-in" style="display:grid"><form class="form" style="margin:0"><button class="btn" type="submit">Send</button></form>
      <p role="status" style="margin:0"></p><button class="linkbtn">Use a code</button></div>`,
  ],
  ["horizontal overflow", '<main style="width:500px">Too wide</main>'],
  ["viewport edge", '<div style="position:absolute;left:0">vm2</div>'],
  ["card edge", '<section class="cz-ask" style="margin-left:20px;border:1px solid">Question</section>'],
  ["overlap", '<p>One</p><p style="margin-top:-32px">Two</p>'],
  ["list markers", '<ul style="padding:0"><li>Copy</li></ul>'],
  ["indent", '<ul style="list-style:none"><li>Copy</li></ul>'],
  ["wrapped button", '<button style="width:60px"><span>Copy</span> link</button>'],
  ["unstyled button", `${reset}<button>Cancel</button>`],
  ["unstyled button: Close", `${reset}<style>p, .x:is(a, button), [title="a, button"] { color: blue }</style><button>Close</button>`],
  ["unstyled field", '<label for="a" style="display:block">Client ID</label><input id="a">'],
  ["label beside field", '<label for="b">Issuer URL</label> <input id="b" class="field">'],
] as const) {
  test(`detects ${problem}`, async ({ page }) => {
    await page.setContent(html);
    expect(await problems(page)).toContainEqual(expect.stringContaining(problem));
  });
}

test("allows adjacent text, clipped labels, authored lists, hidden backgrounds and styled controls", async ({ page }) => {
  await page.setContent(`
    <div style="width:800px" hidden>Hidden</div>
    <div style="position:absolute;left:0">Behind the dialog</div>
    <div role="dialog" style="padding:12px">
      <section class="cz-ask" style="padding:8px">A <strong>question</strong></section>
      <span style="display:inline-block;overflow:hidden;width:32px;white-space:nowrap;text-overflow:ellipsis">Long title</span>
      <button class="cell"><span aria-hidden="true" style="display:block">ME</span>Owner<small style="display:block">Signed in</small></button>
      <button class="cell">macbook<span class="waits" style="display:block">3 unread</span></button>
      <button class="cell"><span class="set-tx"><span style="display:block">A long name on</span><span style="display:block">two lines</span></span></button>
      <ul style="list-style:none;padding:0"><li>Copy</li></ul>
      <div class="cz-body"><ol><li>Step one</li></ol></div>
      ${reset}<style>.btn, .cell, .field { cursor: pointer } .acts button { color: blue }</style>
      <button class="btn">Save</button>
      <span class="acts"><button>Only this session</button></span>
      <div style="display:grid"><label for="c">Name</label><input id="c" class="field"></div>
      <label><input type="checkbox"> I agree</label>
      <div class="set-cell" style="display:flex;gap:12px"><label for="d">Your @name</label><input id="d" class="field"></div>
    </div>`);
  expect(await problems(page)).toEqual([]);
});

test("a rule with commas inside :not(), :is() or a quoted value still styles its button", async ({ page }) => {
  for (const selector of ["main :is(a, button)", "p, .bar button:not(.a, :is(.b, .c))", '[title="a, (b"], .none']) {
    await page.setContent(`${reset}<style>${selector} { color: blue }</style>
      <main class="bar" style="padding:12px"><button title="a, (b">Save</button></main>`);
    expect(await problems(page), selector).toEqual([]);
  }
});
