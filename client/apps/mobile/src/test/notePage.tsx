// Stands in for the note editor's page in component tests: a WebView that answers the app's messages as the page
// does, and lets a test type, move the caret and use a keyboard with real keys.
import { createElement, useEffect, useImperativeHandle, type Ref } from "react";
import { View } from "react-native";
import type { NoteSelection, ToHost, ToPage } from "@cadenza/note-editor/phone";

interface PageState {
  /** Every message the app sent, in order. */
  got: ToPage[];
  text: string;
  count: number;
  /** While true the page takes no other version: a word is being composed. */
  composing: boolean;
  /** How often the app took the caret out of the page, which puts the keyboard away. */
  blurs: number;
  send: (m: ToHost) => void;
}

export const notePage: PageState & {
  reset(): void;
  /** The person types: the page's text becomes this. */
  type(text: string): void;
  select(selection: NoteSelection): void;
  say(m: ToHost): void;
} = {
  got: [],
  text: "",
  count: 0,
  composing: false,
  blurs: 0,
  send: () => undefined,
  reset() {
    Object.assign(notePage, { got: [], text: "", count: 0, composing: false, blurs: 0, send: () => undefined });
  },
  type(text) {
    const changes = [{ from: 0, to: notePage.text.length, insert: text }];
    notePage.text = text;
    notePage.send({ type: "change", count: ++notePage.count, changes, length: text.length, fromVersion: false, composing: false });
  },
  select: (selection) => notePage.send({ type: "selection", selection }),
  say: (m) => notePage.send(m),
};

function receive(js: string): void {
  if (js.includes(".blur()")) notePage.blurs++;
  const json = /receive\((.*)\);true;$/s.exec(js)?.[1];
  if (!json) return;
  const m = JSON.parse(json) as ToPage;
  notePage.got.push(m);
  if (m.type === "open") {
    notePage.text = m.text;
    notePage.count = 0;
    notePage.send({ type: "text", count: 0, text: m.text });
  }
  if (m.type === "apply") {
    const ok = m.count === notePage.count && !notePage.composing;
    if (ok) {
      const changes = [{ from: 0, to: notePage.text.length, insert: m.text }];
      notePage.text = m.text;
      notePage.send({ type: "change", count: ++notePage.count, changes, length: m.text.length, fromVersion: true, composing: false });
    }
    notePage.send({ type: "applied", id: m.id, applied: ok });
  }
}

/** What `jest.mock("react-native-webview", …)` returns. */
export const noteWebView = {
  WebView(props: { ref?: Ref<unknown>; onMessage?: (e: { nativeEvent: { data: string } }) => void }) {
    useImperativeHandle(props.ref, () => ({
      injectJavaScript: receive,
      requestFocus: () => undefined,
      reload: () => notePage.send({ type: "ready" }),
    }));
    const { onMessage } = props;
    useEffect(() => {
      notePage.send = (m) => onMessage?.({ nativeEvent: { data: JSON.stringify(m) } });
      notePage.send({ type: "ready" });
    }, [onMessage]);
    return createElement(View, { testID: "webview" });
  },
};
