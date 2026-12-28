// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mentionCases } from "@cadenza/app-state/test/mentions";
import { buildHostHtml } from "./hostHtml";

/** Runs the host page's bridge in this DOM and returns window.__cz with what the page sent. */
function boot() {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: unknown[] = [];
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m)) };
  w.CadenzaViewer = { renderPost: () => ({ destroy: () => undefined }) };
  new Function(script)();
  return { cz: w.__cz as { mentions?: (names: Record<string, string>) => void; render: (posts: unknown[]) => void }, sent };
}

describe("the host page's HTML", () => {
  it("keeps Markdown and drops scripts, handlers, forms and javascript: links", () => {
    const { cz } = boot();
    cz.render([
      {
        id: "p1",
        title: "t",
        attachments: [],
        summary_html:
          '<p onclick="x()">Hi <a href="javascript:alert(1)">bad</a> <a href="https://ok.test">ok</a></p><script>alert(1)</script>' +
          '<img src="x" onerror="alert(1)"><form action="https://evil.test"><input name="p"></form><iframe src="https://evil.test"></iframe>',
      },
    ]);
    const out = document.querySelector(".cz-host-summary")?.innerHTML ?? "";
    expect(out).not.toMatch(/script|onclick|onerror|javascript:|<form|<iframe/i);
    expect(out).toContain('<a href="https://ok.test">ok</a>');
    expect(out).toContain("Hi ");
  });

  it("keeps links to the web, mail and a place in the text, and none into the server's app", () => {
    const { cz } = boot();
    const keep = ["https://a.test/b", "mailto:mai@a.test", "#part"];
    const drop = ["/settings/clients?name=a", "?page=plan", "../library", "x.md", "notes/plan.md", "//a.test", "java\nscript:x"];
    const pictures = '<img src="beside.png"><img src="//a.test/x.png"><img src="/\\a.test/x.png">';
    const summary_html = [...keep, ...drop].map((href) => `<a href="${href}">x</a>`).join("") + pictures;
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const box = document.querySelector(".cz-host-summary")!;
    expect([...box.querySelectorAll("a")].map((a) => a.getAttribute("href"))).toEqual([...keep, ...drop.map(() => null)]);
    expect([...box.querySelectorAll("img")].map((i) => i.getAttribute("src"))).toEqual(["beside.png", null, null]);
  });

  it("reads an address as the browser does, which passes over control characters", () => {
    const { cz } = boot();
    const bad = ["java&#9;script:x()", "java&#10;script:x()", "&#1;javascript:x()", "/&#9;/other.test/x", "/\\other.test/x"];
    const good = ["https://ok.test/a b", "mailto:a@ok.test", "#top"];
    const summary_html = [...bad, ...good].map((href) => `<a href="${href}">a</a>`).join("");
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const links = [...document.querySelectorAll(".cz-host-summary a")].map((a) => a.getAttribute("href"));
    expect(links).toEqual([...bad.map(() => null), ...good]);
  });

  it("adds no empty line under a picture on a line of its own", () => {
    const { cz } = boot();
    const summary_html = '<p>a<br>\n<img src="x" alt=""><br>\nb<br>\n<img src="y" alt=""> c<br>\nd</p>';
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const lines = document.querySelector(".cz-host-summary p")!.innerHTML.replace(/<img[^>]*>/g, "IMG");
    expect(lines).toBe("a<br>\nIMG\nb<br>\nIMG c<br>\nd");
  });

  it("keeps the side a table's author put a column on", () => {
    const { cz } = boot();
    const summary_html =
      '<table><tr><th style="text-align:right">ms</th><td style="text-align:right">9</td><td style="color:red">x</td></tr></table>';
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const cells = [...document.querySelectorAll(".cz-host-summary :is(th, td)")];
    expect(cells.map((c) => [c.getAttribute("align"), c.getAttribute("style")])).toEqual([
      ["right", null],
      ["right", null],
      [null, null],
    ]);
  });

  it("names a task list's boxes for a screen reader", () => {
    const { cz } = boot();
    const summary_html = '<ul><li><input checked="" disabled="" type="checkbox"> a</li><li><input disabled="" type="checkbox"> b</li></ul>';
    cz.render([{ id: "p1", title: "t", lang: "vi", attachments: [], summary_html }]);
    expect(document.querySelector(".cz-host-summary li")?.closest("[lang]")?.getAttribute("lang")).toBe("vi");
    const boxes = [...document.querySelectorAll(".cz-host-summary input")];
    expect(boxes.map((b) => b.closest("[lang]")?.getAttribute("lang"))).toEqual(["en", "en"]);
    expect(boxes.map((b) => b.getAttribute("aria-label"))).toEqual(["Done", "To do"]);
  });
});

it("lights only shared names in prose and sends the tapped mention", () => {
  const { cz, sent } = boot();
  cz.render([
    {
      id: "p1",
      attachments: [],
      summary_html: '<p>@mai, @hoa. @unknown a@mai <code>@mai</code> <a href="https://example.org">@mai</a></p>',
    },
  ]);
  cz.mentions?.({ mai: "in", hoa: "invited" });
  const lit = [...document.querySelectorAll("button.cz-mention")];
  expect(lit.map((n) => n.textContent)).toEqual(["@mai", "@hoa"]);
  expect(lit[1]?.classList.contains("waiting")).toBe(true);
  (lit[0] as HTMLElement).click();
  expect(sent).toContainEqual({ type: "mention", handle: "mai", k: "k" });
  cz.mentions?.({});
  expect(document.querySelector(".cz-mention")).toBeNull();
});

it("lights new page text after the first render but not file previews", async () => {
  const { cz } = boot();
  cz.render([{ id: "p1", attachments: [], summary_html: "<p>Intro</p>" }]);
  cz.mentions?.({ mai: "in" });
  const page = document.createElement("div");
  page.innerHTML = '<div data-block="text"><p class="cz-md">@mai</p></div><div class="cz-table-file"><p class="cz-md">@mai</p></div>';
  document.querySelector("#posts")!.append(page);
  await new Promise<void>((resolve) => queueMicrotask(resolve));
  expect(page.querySelectorAll("button.cz-mention")).toHaveLength(1);
});

it.each(mentionCases)("matches the server for $why", ({ text, handles, expected }) => {
  const { cz } = boot();
  const summary = document.createElement("p");
  summary.className = "cz-host-summary";
  summary.textContent = text;
  document.querySelector("#posts")!.append(summary);
  cz.mentions?.(Object.fromEntries(handles.map((handle) => [handle, "in"])));
  expect([...summary.querySelectorAll("button")].map((b) => b.textContent)).toEqual(expected);
});

it("includes column names in a table slot but not file previews", () => {
  const { cz } = boot();
  cz.render([{ id: "p1", attachments: [], summary_html: "<p>Intro</p>" }]);
  const slot = document.createElement("div");
  slot.dataset.block = "table";
  slot.innerHTML = '<table class="cz-table"><thead><tr><th scope="col">@mai</th></tr></thead><tbody><tr><td>@lan</td></tr></tbody></table>';
  const preview = slot.cloneNode(true) as HTMLElement;
  preview.className = "cz-table-file";
  document.querySelector("#posts")!.append(slot, preview);
  cz.mentions?.({ mai: "in", lan: "in" });
  expect(preview.querySelector("button.cz-mention")).toBeNull();
  expect([...slot.querySelectorAll("button.cz-mention")].map((b) => b.textContent)).toEqual(["@mai", "@lan"]);
});

it("reads the artifact language without changing other posts", () => {
  const { cz } = boot();
  const post = { id: "p1", title: "t", attachments: [], summary_html: "<p>Xin chào</p>" };
  cz.render([
    { ...post, lang: "vi" },
    { ...post, id: "p2" },
  ]);
  expect(document.querySelector("#post-p1 p")?.closest("[lang]")?.getAttribute("lang")).toBe("vi");
  expect(document.querySelector("#post-p2")?.hasAttribute("lang")).toBe(false);
});
