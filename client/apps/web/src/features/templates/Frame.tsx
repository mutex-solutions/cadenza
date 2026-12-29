// A custom block's sample in a closed frame: nothing its author wrote runs, opens anything or loads anything.
import { frameText } from "@cadenza/viewer";
import { PlainError } from "@cadenza/app-transport";
import { useEffect, useRef } from "react";
import { keepsPaper } from "@cadenza/app-state";
import { useLook } from "../../theme/look.ts";

/** The colours a page gives a block (packages/viewer), so its sample follows the theme as the page will. */
const THEME = ["bg", "surface", "line", "text", "muted", "accent", "good", "bad", "warn"].map((name) => `--cz-${name}`);
const HIGHEST = 448;

function head(html: string): string {
  const root = getComputedStyle(document.documentElement);
  // Only what can be a colour or a list of fonts goes into the frame's style sheet.
  const safe = (value: string) => /^[#\w\s(),.%"'-]+$/.exec(value.trim())?.[0] ?? "inherit";
  const color = (key: string) => safe(root.getPropertyValue(key));
  const vars = THEME.map((key) => `${key}:${color(key)}`);
  const dark = document.documentElement.getAttribute("data-mode") === "dark";
  const paper = keepsPaper(html);
  return (
    `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:">` +
    `<style>:where(:root){color-scheme:${dark && !paper ? "dark" : "light"};${vars.join(";")}}:where(body){margin:0}` +
    `:where(html){color:${paper ? "#000" : color("--cz-text")};background:${paper ? "#fff" : color("--cz-bg")};` +
    `font:14px/1.5 ${safe(root.getPropertyValue("--prose"))};overflow-wrap:anywhere}</style>`
  );
}

/** The small one of a card: a still picture that says nothing about its height. */
export function CardFrame({ html, title }: { html: string; title: string }) {
  useLook();
  const start = head(html);
  // First in the page's head stand our policy and style.
  const text = frameText(html, true, 2, (doc) => {
    doc.head.insertAdjacentHTML("afterbegin", start);
    return `<!doctype html>${doc.documentElement.outerHTML}`;
  });
  const srcDoc = text ?? `<!doctype html>${start}<p>Can't load this page.</p>`;
  return <iframe sandbox="" referrerPolicy="no-referrer" title={title} tabIndex={-1} srcDoc={srcDoc} />;
}

/**
 * The sample in full, drawn by the viewer as a page draws it, so both look the same. Its frame is not of the app's origin:
 * the viewer's own script in it says how high it is, and the policy after that script refuses every other one.
 */
export function Frame({ html, title }: { html: string; title: string }) {
  const root = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let live = true;
    let stop = () => undefined as void;
    void import("@cadenza/viewer").then(
      ({ renderPost }) => {
        if (!live || !root.current) return;
        const block = { name: title, version: 1 };
        const file = { sha256: "sample", name: title, type: "text/html", size: html.length, block };
        const viewer = renderPost(root.current, [{ index: 0, file }], {
          staticBlocks: true,
          blockHeight: HIGHEST,
          inlineHtml: { sample: html },
          resolveFile: () => Promise.reject(new PlainError("A sample has no files.")),
          openLink: () => undefined,
        });
        stop = () => viewer.destroy();
      },
      () => undefined,
    );
    return () => {
      live = false;
      stop();
    };
  }, [html, title]);
  return <div ref={root} className="sample-page" />;
}
