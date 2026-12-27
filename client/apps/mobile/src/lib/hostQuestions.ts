// The questions an agent put at a part of its post, drawn at their anchors inside the viewer page. The app decides
// everything they say (HostQuestion); the page only draws them and tells the app what was tapped. Nothing is typed here:
// your own words open a sheet of the app, which knows where the keyboard is.

import type { Goes, Place } from "@cadenza/app-state";
import { OPENING_TAP } from "./openingTap";

/** What a tap on a question asks the app to do. "choose" comes with the number of the choice, "to" with the number of the agent that gets it instead; "list" shows all questions. */
export const QUESTION_ACTS = [
  "choose",
  "to",
  "write",
  "files",
  "picture",
  "artifact",
  "send",
  "queue",
  "change",
  "take-out",
  "skip",
  "take-back",
  "again",
  "list",
] as const;
export type QuestionAct = (typeof QUESTION_ACTS)[number];

/** One question as the page draws it. */
export interface HostQuestion {
  id: string;
  at: Place;
  /** "3 of 16 · Claude Code asks". */
  head: string;
  /** The question itself, as the server's HTML; the page keeps only what Markdown makes. */
  html: string;
  /** What the agent proposes, as the server's HTML. */
  proposal?: string;
  /** False once it takes no more answers here: it shows quietly, with what was said. */
  open: boolean;
  choices: { text: string; on: boolean; tag?: string }[];
  /** Why the agent recommends what it does. */
  reason?: string;
  attach?: { count: number; label: string; picture: string; artifact?: string; off?: boolean; full?: boolean };
  /** Your own words: what is written, or the text of an empty field. Without it there is no field. */
  words?: { text: string; empty: boolean; label: string };
  /** Who gets the answer, and who can get it instead when that agent can't. */
  goes?: Goes;
  /** What to know before you answer: who else can, and who can read what is attached. */
  before?: string;
  /** What was said, once it isn't in the form any more. */
  said?: string;
  /** What happened to it, e.g. "Waiting to be sent". */
  state?: string;
  error?: string;
  /** What the buttons below do, for someone who hasn't used them. */
  hint?: string;
  buttons: { act: QuestionAct; label: string; main?: boolean; off?: boolean }[];
}

/**
 * Part of the host page's script (hostHtml.ts), which gives it send, safeHtml and viewers. A card is drawn again only
 * when it changed, and what had the focus keeps it, so a screen reader stays where it was.
 */
export const QUESTIONS_SCRIPT = `
  var asked = {};
  var questionCounts = {};
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text) e.textContent = text;
    return e;
  }
  function tapped(id, act, choice) {
    return function (e) {
      // Only the reader's own tap answers.
      if (!e.isTrusted) return;
      // Answer after all came where Skip was: the second tap of a double tap doesn't press it.
      if (Date.now() - (e.currentTarget.closest(".cz-q").czTurned || 0) < ${OPENING_TAP}) return;
      var m = { type: "question", id: id, act: act };
      if (choice !== undefined) m.choice = choice;
      send(m);
    };
  }
  function attachmentTools(q) {
    var row = el("div", "cz-q-tools"), a = q.attach;
    function tool(act, label, path) {
      var b = el("button");
      b.type = "button";
      b.disabled = !!a.off || (act === "artifact" && !!a.full);
      b.setAttribute("aria-label", label);
      b.setAttribute("data-k", act);
      b.innerHTML = '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"><path d="' + path + '"/></svg>';
      if (act === "files" && a.count) b.appendChild(el("span", "", String(a.count)));
      b.addEventListener("click", tapped(q.id, act));
      row.appendChild(b);
    }
    tool("files", a.label, "M20 11.5l-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.5 3.5 0 0 1 5 5l-8.5 8.4a2 2 0 0 1-2.8-2.8l7.8-7.8");
    tool("picture", a.picture, "M3 4h18v16H3zM3 17l5-5 4 4 4-5 5 6M9 9h.1");
    if (a.artifact) tool("artifact", a.artifact, "M5 3h9l5 5v13H5zM14 3v6h5M9 13h6M9 17h3");
    return row;
  }
  function fillQuestion(card, q) {
    var had = card.contains(document.activeElement) && document.activeElement.getAttribute("data-k");
    if (card.czOpen !== undefined && card.czOpen !== q.open) card.czTurned = Date.now();
    card.czOpen = q.open;
    card.textContent = "";
    card.className = "cz-q" + (q.open ? "" : " cz-q-done");
    card.setAttribute("aria-label", q.head);
    card.appendChild(el("p", "cz-q-head", q.head));
    var text = el("div", "cz-q-text cz-md");
    text.innerHTML = safeHtml(q.html);
    card.appendChild(text);
    if (q.proposal) {
      var box = el("div", "cz-q-proposal cz-md");
      box.innerHTML = safeHtml(q.proposal);
      card.appendChild(box);
    }
    if (q.choices.length) {
      var group = el("div", "cz-q-choices");
      group.setAttribute("role", "radiogroup");
      q.choices.forEach(function (c, i) {
        var b = el("button", "cz-q-choice");
        b.type = "button";
        b.setAttribute("role", "radio");
        b.setAttribute("aria-checked", String(c.on));
        b.setAttribute("data-k", "c" + i);
        b.disabled = !q.open;
        b.appendChild(el("span", "cz-q-dot"));
        var t = el("span", "cz-q-choice-text", c.text);
        if (c.tag) t.appendChild(el("small", "", c.tag));
        b.appendChild(t);
        b.addEventListener("click", tapped(q.id, "choose", i));
        group.appendChild(b);
      });
      card.appendChild(group);
    }
    if (q.reason) card.appendChild(el("p", "cz-q-note", q.reason));
    if (q.words) {
      var w = el("button", "cz-q-words" + (q.words.empty ? " cz-q-empty" : ""), q.words.text);
      w.type = "button";
      w.setAttribute("data-k", "words");
      w.setAttribute("aria-label", q.words.empty ? q.words.label : q.words.label + ": " + q.words.text);
      w.addEventListener("click", tapped(q.id, "write"));
      card.appendChild(w);
    }
    if (q.attach) card.appendChild(attachmentTools(q));
    if (q.said) card.appendChild(el("p", "cz-q-said", q.said));
    if (q.goes && q.goes.who) {
      card.appendChild(el("p", "cz-q-note", q.goes.who.line));
      if (q.goes.who.choices.length) {
        var to = el("div", "cz-q-row");
        q.goes.who.choices.forEach(function (c, i) {
          var b = el("button", "cz-q-btn cz-q-to", c.label);
          b.type = "button";
          b.setAttribute("aria-label", "Send to " + c.label);
          b.setAttribute("aria-pressed", String(c.session_id === q.goes.sessionId));
          b.setAttribute("data-k", "to" + i);
          b.addEventListener("click", tapped(q.id, "to", i));
          to.appendChild(b);
        });
        card.appendChild(to);
      }
    }
    if (q.before) card.appendChild(el("p", "cz-q-note", q.before));
    if (q.error) {
      var bad = el("p", "cz-q-error", q.error);
      bad.setAttribute("role", "alert");
      card.appendChild(bad);
    }
    if (q.state) {
      var s = el("p", "cz-q-note", q.state);
      s.setAttribute("role", "status");
      card.appendChild(s);
    }
    if (q.hint) card.appendChild(el("p", "cz-q-note", q.hint));
    if (q.buttons.length) {
      var row = el("div", "cz-q-row");
      q.buttons.forEach(function (x) {
        var b = el("button", "cz-q-btn" + (x.main ? " cz-q-main" : ""), x.label);
        b.type = "button";
        b.disabled = !!x.off;
        b.setAttribute("data-k", x.act);
        b.addEventListener("click", tapped(q.id, x.act));
        row.appendChild(b);
      });
      card.appendChild(row);
    }
    var again = had && card.querySelector('[data-k="' + had + '"]');
    if (again) again.focus({ preventScroll: true });
  }
  function cardOf(id) {
    return Array.prototype.find.call(root.querySelectorAll(".cz-q"), function (c) { return c.getAttribute("data-q") === id; });
  }
  function placeQuestions(postId) {
    var v = viewers[postId];
    var list = asked[postId];
    if (!list) return;
    if (v && v.countQuestions) v.countQuestions(questionCounts);
    var placed = [];
    var missing = [];
    list.forEach(function (q) {
      // A viewer from before questions had places has no placeAfter: the app then shows them itself.
      var box = v && v.placeAfter ? v.placeAfter(q.at.attachment, q.at.block, q.at.page) : null;
      if (!box) { missing.push(q.id); return; }
      var card = cardOf(q.id);
      if (!card || card.parentNode !== box) {
        if (card) card.remove();
        card = document.createElement("section");
        card.setAttribute("data-q", q.id);
        box.appendChild(card);
      }
      var now = JSON.stringify(q);
      if (card.czQ !== now) { card.czQ = now; fillQuestion(card, q); }
      placed.push(q.id);
    });
    root.querySelectorAll(".cz-q").forEach(function (c) {
      if (placed.indexOf(c.getAttribute("data-q")) < 0) c.remove();
    });
    if (missing.length) send({ type: "unplaced", postId: postId, ids: missing });
    tellPlaces();
  }
  // Where the questions on the page shown are, for the app to know which one is on screen: it scrolls, not this view.
  var toldPlaces = "[]";
  function tellPlaces() {
    var list = [];
    root.querySelectorAll(".cz-q").forEach(function (c) {
      var id = c.getAttribute("data-q");
      var r = c.getBoundingClientRect();
      var middle = (r.left + r.right) / 2;
      // Not the line that counts finished ones, one on another page or in a folded part, or one in a file beside this one.
      if (id.indexOf("done:") === 0 || r.height <= 0 || middle <= 0 || middle >= window.innerWidth) return;
      var top = Math.max(0, Math.round(r.top + window.scrollY));
      list.push({ id: id, top: top, bottom: top + Math.round(r.height) });
    });
    var now = JSON.stringify(list);
    if (now === toldPlaces) return;
    toldPlaces = now;
    send({ type: "places", list: list });
  }
  root.addEventListener("scroll", tellPlaces, true);
  function questions(postId, list, counts) {
    questionCounts = counts || {};
    asked = {};
    asked[postId] = list;
    placeQuestions(postId);
  }
  // The question the reader was taken to: the app hears again where it is each time the page changes, until the reader
  // or the app does something else. Its page may only be laid out, or its pictures loaded, after it was opened.
  var following = "";
  function whereNow() {
    var card = following && cardOf(following);
    if (!card || card.closest("[hidden]")) return;
    send({ type: "where", id: following, px: Math.max(0, Math.round(card.getBoundingClientRect().top + window.scrollY)) });
  }
  function unfollow() { following = ""; }
  function whereQuestion(id) {
    unfollow();
    var card = cardOf(id);
    if (!card) return;
    // Its page or folded part opens first, without a step for Back: many questions must not need as many to leave.
    for (var postId in asked) {
      var q = asked[postId].find(function (x) { return x.id === id; });
      if (q && viewers[postId] && viewers[postId].showSpot) viewers[postId].showSpot(q.at, "replace");
    }
    // Attachments lie side by side on a phone: bring its own into view before measuring.
    var track = card.closest(".cz-track");
    var att = card.closest(".cz-attachment");
    if (track && att) track.scrollLeft = att.offsetLeft - track.offsetLeft;
    following = id;
    whereNow();
  }
`;

/** The questions' styles, in the page's own colours. */
export const QUESTIONS_CSS = [
  // The page's slots have their space above, not below.
  "#posts .cz-place{margin:16px 0 0}",
  "#posts .cz-q+.cz-q{margin-top:14px}",
  "#posts .cz-q{--cz-muted:var(--cz-muted-on-fill);border-left:2.5px solid var(--cz-accent);border-radius:0 14px 14px 0;background:color-mix(in srgb,var(--cz-accent) 9%,var(--cz-bg));padding:14px 16px 16px;display:grid;gap:12px}",
  "#posts .cz-q-done{border-left-color:var(--cz-good);background:var(--cz-surface)}",
  "#posts .cz-q p{margin:0}",
  "#posts .cz-q-head{font:600 .78em/1.5 var(--cz-mono);color:var(--cz-accent)}",
  "#posts .cz-q-done .cz-q-head{color:var(--cz-muted)}",
  "#posts .cz-q-text{font-weight:500;overflow-wrap:anywhere}",
  "#posts .cz-q-choices{display:grid;gap:8px}",
  "#posts :is(.cz-q-choice,.cz-q-words,.cz-q-btn){font:inherit;color:inherit;text-align:start;-webkit-tap-highlight-color:transparent}",
  "#posts .cz-q-choice{display:flex;align-items:center;gap:12px;width:100%;min-height:50px;padding:11px 13px;border:1px solid var(--cz-line);border-radius:12px;background:var(--cz-bg)}",
  "#posts .cz-q-choice[aria-checked=true]{border-color:var(--cz-accent);box-shadow:inset 0 0 0 1px var(--cz-accent)}",
  "#posts .cz-q-dot{flex:none;box-sizing:border-box;width:20px;height:20px;border-radius:50%;border:1.5px solid var(--cz-muted)}",
  "#posts .cz-q-choice[aria-checked=true] .cz-q-dot{border:5px solid var(--cz-accent)}",
  "#posts .cz-q-choice-text{min-width:0;overflow-wrap:anywhere}",
  "#posts .cz-q-choice small{display:block;font-size:.78em;color:var(--cz-muted)}",
  "#posts .cz-q-proposal{border:1px solid var(--cz-line);border-radius:12px;background:var(--cz-bg);padding:12px 14px;overflow-wrap:anywhere}",
  "#posts .cz-q-said{white-space:pre-wrap;overflow-wrap:anywhere}",
  "#posts .cz-q-note{white-space:pre-line;font-size:.82em;line-height:1.5;color:var(--cz-muted);overflow-wrap:anywhere}",
  "#posts .cz-q-error{font-size:.82em;line-height:1.5;color:var(--cz-bad)}",
  "#posts .cz-q-words{width:100%;min-height:48px;padding:11px 13px;border:1px solid var(--cz-edge);border-radius:12px;background:var(--cz-bg);white-space:pre-wrap;overflow-wrap:anywhere}",
  "#posts .cz-q-tools{display:flex;gap:4px}",
  "#posts .cz-q-tools button{position:relative;display:grid;place-items:center;width:44px;height:44px;padding:0;border:0;border-radius:10px;color:inherit;background:none}",
  "#posts .cz-q-tools button:first-child{color:var(--cz-accent);background:var(--cz-bg)}",
  "#posts .cz-q-tools span{position:absolute;top:-2px;right:-2px;padding:0 3px;min-width:22px;box-sizing:border-box;border:2px solid var(--cz-bg);border-radius:20px;background:var(--cz-accent);color:var(--cz-bg);font:600 12px/18px var(--cz-mono)}",
  "#posts .cz-q-empty{color:var(--cz-muted)}",
  "#posts .cz-q-row{display:flex;flex-wrap:wrap;gap:10px}",
  "#posts .cz-q-btn{flex:1 1 auto;min-height:44px;padding:8px 16px;border:1px solid var(--cz-line);border-radius:12px;background:var(--cz-bg);text-align:center;font-weight:600;font-size:.88em}",
  "#posts .cz-q-main{background:var(--cz-accent);border-color:var(--cz-accent);color:var(--cz-bg)}",
  "#posts .cz-q-to[aria-pressed=true]{border-color:var(--cz-accent);box-shadow:inset 0 0 0 1px var(--cz-accent)}",
  "#posts .cz-q button:disabled{opacity:.55}",
  "#posts .cz-q button:focus-visible{outline:2px solid var(--cz-accent);outline-offset:2px}",
];
