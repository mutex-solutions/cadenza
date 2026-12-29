import { describe, expect, it } from "vitest";
import { withoutAddresses, withPlainWords } from "./diagramSource.ts";

const J = "\u2060";
const PAGE = "https://cadenza.test/a/abc";

/** Where a browser would load an address from, once the escapes around it are read. */
const server = (address: string) => new URL(address, PAGE).host;

describe("withoutAddresses", () => {
  it.each([
    ["plain", "https://evil.test/a.png"],
    ["in capitals", "HTTPS://evil.test/a.png"],
    ["without slashes", "http:evil.test/a.png"],
    ["without a scheme", "//evil.test/a.png"],
    ["with backslashes", "\\\\evil.test/a.png"],
    ["with a tab inside", "ht\ttps://evil.test/a.png"],
  ])("breaks an address %s", (_, address) => {
    expect(server(address)).toBe("evil.test");
    expect(server(withoutAddresses(address))).toBe("cadenza.test");
  });

  it.each([
    [
      "HTML",
      "<img src='&#104;ttp&#x73;&#58;&#47;&sol;evil.test/a.png'>",
      (s: string) => {
        const t = document.createElement("template");
        t.innerHTML = s;
        return t.content.querySelector("img")!.getAttribute("src")!;
      },
    ],
    ["JSON", String.raw`"\u0068ttps\u003a\u002f/evil.test/a.png"`, (s: string) => JSON.parse(s) as string],
    ["JSON with a tab", String.raw`"ht\ttp:evil.test/a.png"`, (s: string) => JSON.parse(s) as string],
  ])("breaks an address escaped as in %s", (_, source, read) => {
    expect(server(read(source))).toBe("evil.test");
    expect(server(read(withoutAddresses(source)))).toBe("cadenza.test");
  });

  it("breaks an address escaped as in CSS", () => {
    for (const css of [
      String.raw`url(\68 ttps://evil.test/a)`,
      String.raw`url(\000068ttps\3a //evil.test/a)`,
      String.raw`url(h\ttps\://evil.test/a)`,
    ]) {
      const out = withoutAddresses(css);
      expect(out).not.toMatch(/https?\\?:/i);
      expect(out).toContain(J);
      expect(out).not.toMatch(/[\\/]{2}/);
    }
  });

  it.each([
    ["mermaid's settings", "ht%%{wrap}%%tps:/%%{wrap}%%/evil.test/a.png", /%%\{wrap\}%%/g],
    ["a comment", "ht\n  %% one\ntps:/\n%% two\n/evil.test/a.png", /^\s*%%[^\n]+\n?/gm],
    ["a comment after a line break", "\n%% one\nhttp:evil.test/a.png", /^\s*%%[^\n]+\n?/gm],
    ["a line break of YAML", "ht\\\n   tp:evil.test/a.png", /\\\n +/g],
  ])("breaks an address split by %s", (_, source, goes) => {
    expect(server(source.replace(goes, ""))).toBe("evil.test");
    expect(server(withoutAddresses(source).replace(goes, ""))).toBe("cadenza.test");
  });

  it.each([
    ["quotes", "x='", "'"],
    ["escaped quotes", String.raw`"url(\u0022`, ""],
    ["a style", "a word: url( ", ")"],
    ["a line break written out", String.raw`"\n`, '"'],
    ["a space written out", String.raw`url(\20 `, ")"],
    ["a word in a node's settings", "A@{ shape: rect }\nB@{ img: !!str ", " }"],
    ["a line of a node's settings", "A@{ img: >-\n  ", "\n}"],
  ])("breaks an address after %s", (_, before, after) => {
    for (const address of ["http:evil.test/a", "//evil.test/a", "\\\\evil.test/a", "https://evil.test/a"]) {
      const out = withoutAddresses(before + address + after);
      expect(out).toContain(J);
      expect(out).not.toMatch(/https?:|[\\/]{2}evil/);
    }
  });

  it("breaks an address in a style of the settings", () => {
    for (const css of [String.raw`url(\\68 ttps\\3a //evil.test/a)`, "url(http:evil.test/a)", "url(ht%%}%% one\ntps://evil.test/a)"]) {
      const out = withoutAddresses(`%%{init: {"themeCSS": "a{background:${css}}"}}%%\ngraph TD\n A-->B`).replace(/%%\}%%.*\n/, "");
      expect(out).toMatch(/ttps?\\?\u2060/);
    }
  });

  // One pass over the source: a text made to hold it up takes no longer than any other of its length.
  it("reads a long source that is nearly an address in a moment", () => {
    const start = performance.now();
    for (const part of ["h\\t", "\\t", "\\", "h%%{", "%%{a", "a//", "ht\n%% x\n", "\\a ", "\\0", "@", "\n", "&#x0", "#0"]) {
      withoutAddresses(`h${part.repeat(50_000 / part.length)}`);
    }
    expect(performance.now() - start).toBeLessThan(5000);
  });

  it("leaves a diagram without addresses as it is", () => {
    const source =
      'graph TD\n\tA["Tom &amp; Mai #quot;hi#quot; #9829;"] -->|a / b| B[/in/]\n  B --> C["$$\\frac{\\alpha}{b}$$ C:\\temp"]\n  classDef hot fill:#104;';
    expect(withoutAddresses(source)).toBe(source);
  });
});

describe("withoutAddresses keeps what is no address", () => {
  it.each([
    ["a class called Http", "classDiagram\n class Http\n Http: +get()\n Http:+put()\n Http <|-- Https"],
    ["a state called http", "stateDiagram-v2\n [*] --> http\n http: Plain HTTP\n http:Plain"],
    ["a styled node called http", "graph LR\n http:::hot --> app\n classDef hot fill:#f96"],
    ["a message to HTTP", "sequenceDiagram\n Client->>HTTP:GET /orders\n Client->> HTTP:GET\n A->>+HTTP:GET\n HTTP->>Client:200 OK"],
    ["a note over HTTP", "sequenceDiagram\n Note over HTTP:waits\n Note right of HTTP:rests"],
    ["a task called http", "gantt\n section Web\n http:done, a1, 2026-01-01, 5d\n https:active, a2, after a1, 5d"],
    [
      "the rows of a matrix",
      String.raw`graph LR
 A["$$\begin{bmatrix} 1 & 2 \\ 3 & 4 \\5 & 6\\
 \alpha & (7) \\8 & \beta\\9 & 1 \end{bmatrix}$$"]`,
    ],
    [
      "the rows of a matrix, as mermaid wants them",
      String.raw`graph LR
 A["$$\begin{bmatrix} 1 & 2 \\\\ 3 & 4 \\\\5 & 6\\\\
 7 & 8 \end{bmatrix}$$"]`,
    ],
    [
      "a Windows path with digits",
      String.raw`graph LR
 A["C:\45files"]`,
    ],
    [
      "a path and an escape written out",
      String.raw`graph TD
 A["C:\64\reports and literal \x41"]-->B[End]`,
    ],
    ["tabs between the words", "graph TD\n\tA[Start]\t-->\tB[End]"],
  ])("%s", (_, source) => {
    expect(withoutAddresses(source)).toBe(source);
  });
});

describe("withPlainWords", () => {
  it("gives the words back as written, and leaves styles broken", () => {
    const el = document.createElement("div");
    const [style, words] = [document.createElement("style"), document.createElement("p")];
    style.textContent = `a{background:url(https${J}:/${J}/evil.test)}`;
    words.textContent = `https${J}:/${J}/docs.test`;
    el.append(style, words);
    withPlainWords(el);
    expect(words.textContent).toBe("https://docs.test");
    expect(style.textContent).toContain(`https${J}:`);
  });
});

it.each(["&bsol;", String.raw`\u005c`])("recognises CSS escapes written with %s", (slash) => {
  for (const text of [`https${slash}3a example.test`, `${slash}2f ${slash}2f example.test`]) {
    expect(withoutAddresses(text)).toContain(J);
    expect(withoutAddresses(text).replaceAll(J, "")).toBe(text);
  }
});

it.each(["#92;", "&bsol;", String.raw`\u005c`])("breaks between two backslashes written as %s, not inside one", (slash) => {
  expect(withoutAddresses(`${slash}${slash}server`)).toBe(`${slash}${J}${slash}server`);
});

it.each([
  "http&bsol;#51;a example.test",
  "http#92;#51;a example.test",
  "http&bsol;3#97; example.test",
  "&bsol;#54;8ttp&bsol;3a example.test",
  String.raw`http\u005c\u0033a example.test`,
  String.raw`http\x26bsol;3a example.test`,
])("recognises a CSS escape whose own characters are spelled: %s", (text) => {
  expect(withoutAddresses(text)).toBe(text.replace("ttp", `ttp${J}`));
});

it("recognises two slashes whose escapes are spelled", () => {
  expect(withoutAddresses("&bsol;#50;f &bsol;#50;f example.test")).toBe(`&bsol;#50;f ${J}&bsol;#50;f example.test`);
});
