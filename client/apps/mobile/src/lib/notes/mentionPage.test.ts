// @vitest-environment happy-dom
// The editor the phone ships: an inline mark must leave Markdown and the undo history alone.
import { mentionPattern } from "@cadenza/app-state";

import { expect, it } from "vitest";
it.each([
  ["Hi @mai.", "mai"],
  ["Chị _@mai_ ơi.", "mai"],
  ["__@mai__", "mai"],
  ["_waiting for @mai_", "mai"],
  ["Chị _@mai_tran_ ơi.", "mai_tran"],
  ["Hi @mai_", "mai_"],
] as const)("lights and opens only a shared mention without changing the text: %s", (phrase, handle) => {
  document.body.replaceChildren();
  const html = Object.values(import.meta.glob(["../../../assets/note/editor.html"], { query: "?raw", import: "default", eager: true }))[0]!;
  const sent: unknown[] = [];
  const w = window as unknown as {
    ReactNativeWebView: { postMessage: (s: string) => void };
    CadenzaNoteEditor: { receive: (m: unknown) => void };
  };
  w.ReactNativeWebView = { postMessage: (s) => sent.push(JSON.parse(s)) };
  new Function(html.slice(html.lastIndexOf("<script>") + 8, html.lastIndexOf("</script>")))();
  const send = w.CadenzaNoteEditor.receive;
  const text = "Title\n" + phrase + " And `@mai` [@mai](https://example.org) me@mai @other\n```\n@mai\n```";
  send({ type: "open", text, titleLine: true });
  send({ type: "mentions", pattern: mentionPattern, names: { mai: "invited", mai_: "in", mai_tran: "in" } });
  const marks = [...document.querySelectorAll<HTMLElement>(".md-mention")];
  expect(marks.map((m) => m.textContent)).toEqual([`@${handle}`]);
  marks[0]!.click();
  expect(sent).toContainEqual({ type: "mention", handle });
  send({ type: "mentions", pattern: mentionPattern, names: {} });
  expect(document.querySelector(".md-mention")).toBeNull();
  send({ type: "text" });
  expect(sent.at(-1)).toMatchObject({ type: "text", text, count: 0 });
});
