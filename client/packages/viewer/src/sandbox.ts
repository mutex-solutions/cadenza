// Keep agent pages in an opaque frame. A srcdoc inherits the host CSP, so a host that pins its scripts gives the page its own frame document.
import { isWebUrl, openLink } from "./dom.ts";
import type { Ctx } from "./types.ts";

export const WEBPAGE_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:";

// Run before any page code so only this handler holds the port. A bare # in a srcdoc would resolve against the host URL.
// Besides links it reports how tall the page is and whether it brings colors of its own, and takes the reader's look
// as the text of the one style before it. No backslash and no backtick in it: the server pins its hash.
// The height is the scroll height while something sticks out, else the bottom of what the body holds, so a page can
// get shorter too; "pad" is the last margin that only the scroll height counts.
const LINK_SCRIPT = `(() => {
  if (parent === window) return;
  const {port1, port2} = new MessageChannel();
  const send = port1.postMessage.bind(port1);
  const look = document.currentScript && document.currentScript.previousElementSibling;
  const later = setTimeout.bind(window);
  const root = document.documentElement;
  parent.postMessage("cz-page-links", "*", [port2]);
  window.addEventListener("click", event => {
    if (event.defaultPrevented) return;
    const link = event.target.closest?.("a[href],area[href]");
    if (!link) return;
    event.preventDefault();
    const href = link.getAttribute("href").trim();
    if (href.startsWith("#")) location.href = location.href.split("#")[0] + href;
    else if (event.isTrusted) send(href);
  });
  if (!look || look.tagName !== "STYLE") return;
  // The reader's theme, laid over the page's own colors: grays become the theme's, in their order; colors that mean
  // something stay. Each value the page wrote is kept, so another theme or Original starts from it again.
  const pen = document.createElement("canvas").getContext("2d");
  const seen = new Map();
  const parse = token => {
    let out = seen.get(token);
    if (out !== undefined) return out;
    out = null;
    if (pen && token && token.toLowerCase() !== "currentcolor") {
      pen.fillStyle = "#010203";
      pen.fillStyle = token;
      const text = pen.fillStyle;
      if (text !== "#010203" || token === "#010203") {
        if (text[0] === "#") out = [1, 3, 5].map(at => parseInt(text.slice(at, at + 2), 16)).concat(1);
        else if (text.slice(0, 3) === "rgb") {
          const n = text.replace(/[^0-9.]+/g, " ").trim().split(" ").map(Number);
          if (n.length === 4) out = n;
        } else {
          // Written another way (a mix, another color space): painted, and read from the dot.
          pen.clearRect(0, 0, 1, 1);
          pen.fillRect(0, 0, 1, 1);
          const dot = pen.getImageData(0, 0, 1, 1).data;
          out = [dot[0], dot[1], dot[2], Math.round(dot[3] / 2.55) / 100];
        }
      }
    }
    if (seen.size > 4000) seen.clear();
    seen.set(token, out);
    return out;
  };
  const lum = c => {
    const [r, g, b] = c.slice(0, 3).map(v => (v / 255 <= 0.03928 ? v / 3294.6 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);
  const spread = c => Math.max(c[0], c[1], c[2]) - Math.min(c[0], c[1], c[2]);
  const lightOf = c => (Math.max(c[0], c[1], c[2]) + Math.min(c[0], c[1], c[2])) / 510;
  const gray = c => {
    const d = spread(c), l = lightOf(c);
    return d <= 12 || d / (255 * (1 - Math.abs(2 * l - 1))) <= 0.28 || (l < 0.22 && d <= 64) || (l > 0.8 && d <= 16);
  };
  const mix = (a, b, t) => [0, 1, 2].map(at => Math.round(a[at] + (b[at] - a[at]) * t));
  const along = (stops, n) => {
    for (let at = 1; at < stops.length; at++)
      if (n <= stops[at][0]) return mix(stops[at - 1][1], stops[at][1], (n - stops[at - 1][0]) / (stops[at][0] - stops[at - 1][0] || 1));
    return stops[stops.length - 1][1];
  };
  const hsl = c => {
    const [r, g, b] = c.slice(0, 3).map(v => v / 255);
    const hi = Math.max(r, g, b), d = hi - Math.min(r, g, b), l = hi - d / 2;
    const h = !d ? 0 : hi === r ? (g - b) / d : hi === g ? (b - r) / d + 2 : (r - g) / d + 4;
    return [(h * 60 + 360) % 360, d ? d / (1 - Math.abs(2 * l - 1)) : 0, l];
  };
  const rgb = (h, s, l) => [0, 8, 4].map(n => {
    const k = (n + h / 30) % 12;
    return Math.round(255 * (l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1))));
  });
  const mine = "var(--" + "cz-";
  const mentions = text => text.split(mine).length;
  let T = null, lookText = null, gen = 0, page = -1, paper = null, dirty = true;
  let uses = false, dark = false, scheme = false, mock = false, moves = false, picture = false, colors = false;
  const fonts = new Set();
  const pictures = [];
  const memo = new Map();
  // How far a gray is from the page's own background, 0 to 1, and what the theme has at that distance.
  const turn = (c, role) => {
    const n = Math.abs(lightOf(c) - page) / Math.max(page, 1 - page);
    const same = page >= 0.5 !== T.dark;
    if (role === "back" && paper && c.slice(0, 3).join() === paper.slice(0, 3).join()) return T.bg;
    if (!gray(c)) {
      // A pale tint behind text (a green cell, a yellow note) keeps its hue and goes to the theme's side.
      if (role !== "back" || same || n > 0.3) return null;
      const [h, sat] = hsl(c);
      return rgb(h, Math.min(sat, 0.6), lightOf(T.bg) + (T.dark ? 1 : -1) * (0.08 + n * 0.4));
    }
    if (role === "shade" && lightOf(c) < 0.5) return null;
    if (role === "any") role = n < 0.3 ? "back" : "ink";
    if (role === "ink")
      return along(same ? [[0, T.bg], [0.5, T.muted], [0.85, T.text], [1, T.text]] : [[0, T.text], [0.2, T.text], [0.5, T.muted], [0.85, T.text], [1, T.text]], n);
    if (role === "line") return along([[0, T.bg], [0.05, T.line], [0.3, T.line], [0.6, T.muted], [1, T.text]], n);
    const mid = mix(T.line, T.muted, 0.6);
    // A card lighter than a gray page is raised from it: the theme's surface, whatever the theme's direction.
    if (n <= 0.5 && n > 0.02 && lightOf(c) > page === page >= 0.5) return T.surface;
    if (n <= 0.5) return along([[0, T.bg], [0.03, T.surface], [0.1, T.line], [0.5, mid]], n);
    // A block of the other kind (a dark bar on a light page): a veil stays a veil, a block stays apart.
    if (c[3] < 1) return T.text;
    return same ? along([[0.5, mid], [1, T.text]], n) : mix(T.surface, T.text, 0.14);
  };
  const WORD = /url[(][^)]*[)]|"[^"]*"|'[^']*'|#[0-9a-f]{3,8}|(rgb|hsl)a?[(][^()]*[)]|[-_a-z][-_a-z0-9]*/gi;
  const value = (text, role, on) => {
    const key = role + on + text;
    let out = memo.get(key);
    if (out !== undefined) return out;
    out = text.replace(WORD, token => {
      if (token[0] === '"' || token[0] === "'" || token.slice(0, 4).toLowerCase() === "url(") return token;
      const c = parse(token);
      if (!c || !c[3]) return token;
      colors = true;
      const to = on ? turn(c, role) : null;
      if (!to) return token;
      return (c[3] < 1 ? "rgba(" : "rgb(") + to.slice(0, 3).join(", ") + (c[3] < 1 ? ", " + c[3] : "") + ")";
    });
    if (memo.size > 4000) memo.clear();
    memo.set(key, out);
    return out;
  };
  // System, sans and serif stacks become the reader's font, code fonts the reader's; a font the page brought stays.
  const family = text => {
    const low = text.toLowerCase();
    for (const name of fonts) if (low.indexOf(name) >= 0) return text;
    if (["inherit", "initial", "unset", "revert", "cursive", "fantasy", "emoji", "math", mine].some(word => low.indexOf(word) >= 0)) return text;
    return mine + (["mono", "courier", "consolas", "menlo"].some(word => low.indexOf(word) >= 0) ? "mono)" : "font)");
  };
  const roleOf = name =>
    name === "font-family" ? "font"
    : name === "background-color" || name === "background-image" ? "back"
    : name === "box-shadow" || name === "text-shadow" ? "shade"
    : name.slice(0, 2) === "--" ? (name.slice(0, 5) === "--cz-" ? "" : "any")
    : name === "fill" || name === "stroke" || name === "stop-color" || name === "flood-color" ? "any"
    : name.slice(-5) !== "color" ? ""
    : ["border", "outline", "rule"].some(word => name.indexOf(word) >= 0) ? "line" : "ink";
  const ATTRS = [["fill", "fill", "any"], ["stroke", "stroke", "any"], ["stop-color", "stop-color", "any"], ["bgcolor", "background-color", "back"], ["color", "color", "ink"]];
  const kept = new WeakMap();
  const fixed = new Map();
  // One rule or one element's own style: what the page wrote, and what stands there for it now.
  const decl = (style, on, el) => {
    let k = kept.get(style);
    const sign = () => style.cssText + (el ? ATTRS.map(a => el.getAttribute(a[0])).join("|") : "");
    if (k && k.gen === gen && k.sign === sign()) return;
    if (!k) kept.set(style, (k = {props: new Map()}));
    const tall = style.getPropertyValue("height");
    if (["100vh", "100dvh", "100svh"].some(word => tall.indexOf(word) >= 0)) mock = true;
    if (style.getPropertyValue("color-scheme")) scheme = true;
    if (style.getPropertyValue("transition-duration") || style.getPropertyValue("transition")) moves = true;
    const names = [...k.props.keys()];
    for (let at = 0; at < style.length; at++) if (names.indexOf(style[at]) < 0) names.push(style[at]);
    for (const name of names) {
      const role = roleOf(name);
      if (!role) continue;
      const cur = style.getPropertyValue(name);
      const e = k.props.get(name);
      const ours = e && cur === e[2];
      if ((ours && e[3]) || (el && fixed.has(el) && fixed.get(el)[3] === name && fixed.get(el)[2] === cur)) continue;
      const orig = ours ? e[0] : cur;
      const prio = ours ? e[1] : style.getPropertyPriority(name);
      if (!orig || orig.length > 600 || (name === "background-image" && orig.indexOf("gradient") < 0)) {
        k.props.delete(name);
        continue;
      }
      const next = role === "font" ? (on ? family(orig) : orig) : value(orig, role, on);
      if (next !== cur) style.setProperty(name, next, prio);
      if (next !== orig) k.props.set(name, [orig, prio, style.getPropertyValue(name)]);
      else k.props.delete(name);
    }
    if (el)
      for (const [attr, name, role] of ATTRS) {
        const raw = el.getAttribute(attr);
        const e = k.props.get(name);
        const cur = style.getPropertyValue(name);
        if (raw === null || (cur && !(e && e[3] && cur === e[2]))) continue;
        const next = value(raw, role, on);
        if (next !== raw) {
          style.setProperty(name, next);
          k.props.set(name, ["", "", style.getPropertyValue(name), true]);
        } else if (cur) {
          style.removeProperty(name);
          k.props.delete(name);
        }
      }
    k.gen = gen;
    k.sign = sign();
  };
  const rulesOf = (rules, on) => {
    for (let at = 0; at < rules.length && at < 20000; at++) {
      const rule = rules[at];
      if (((rule.media && rule.media.mediaText) || "").indexOf("prefers-color-scheme") >= 0) scheme = true;
      if (rule.style) {
        if (rule.selectorText === undefined && rule.cssText.slice(0, 10) === "@font-face") {
          const name = rule.style.getPropertyValue("font-family").split('"').join("").split("'").join("").trim().toLowerCase();
          if (name) fonts.add(name);
          continue;
        }
        if (rule.selectorText && rule.style.getPropertyValue("background-image").indexOf("url(") >= 0 && pictures.indexOf(rule.selectorText) < 0)
          pictures.push(rule.selectorText);
        decl(rule.style, on);
      }
      if (rule.cssRules) rulesOf(rule.cssRules, on);
    }
  };
  const all = on => {
    for (const sheet of [...document.styleSheets, ...(document.adoptedStyleSheets || [])]) {
      if (sheet.ownerNode === look) continue;
      try {
        rulesOf(sheet.cssRules, on);
      } catch (e) {}
    }
    const marked = root.querySelectorAll("[style],[fill],[stroke],[stop-color],[bgcolor],[color]");
    for (let at = 0; at < marked.length && at < 20000; at++) if (marked[at].style) decl(marked[at].style, on, marked[at]);
    for (const selector of pictures.splice(0, 20)) {
      try {
        for (const el of document.querySelectorAll(selector)) {
          const box = el.getBoundingClientRect();
          if (box.width * box.height >= innerWidth * innerHeight / 4) picture = true;
        }
      } catch (e) {}
    }
  };
  // The page's own background, read once, before anything of it is changed.
  const first = () => {
    const base = getComputedStyle(root), body = getComputedStyle(document.body);
    uses = mentions(root.outerHTML) > mentions(look.textContent);
    if (document.querySelector("meta[name=color-scheme]")) scheme = true;
    let own = null;
    for (const cs of [body, base]) {
      const image = cs.backgroundImage;
      if (image.indexOf("url(") >= 0) picture = true;
      const c = parse(image.indexOf("gradient") >= 0 ? (image.match(/rgba?[(][^)]*[)]/) || [""])[0] : cs.backgroundColor);
      if (!own && c && c[3] >= 0.5 && !(cs === base && c.slice(0, 3).join() === T.bg.slice(0, 3).join())) own = c;
    }
    paper = own;
    page = own ? lightOf(own) : 1;
    dark = !!own && (page < 0.45 || (!gray(own) && spread(own) > 60));
  };
  // Rules of its own for light and dark count where they give what the reader's screen has; they follow the device.
  const agrees = () => !!T && (paper ? page < 0.5 : matchMedia("(prefers-color-scheme: dark)").matches) === T.dark;
  const design = () => !uses && (dark || mock || picture || (scheme && agrees()));
  const unfix = () => {
    for (const [el, [was, prio, ours, name]] of fixed) {
      if (el.style.getPropertyValue(name) !== ours) continue;
      if (was) el.style.setProperty(name, was, prio);
      else el.style.removeProperty(name);
    }
    fixed.clear();
  };
  // Text that would be hard to read on what is under it now is moved, a gray toward the theme's text, a color toward
  // white or black, only as far as it takes.
  const readable = () => {
    const under = new Map();
    const backOf = el => {
      if (!el || el === document) return T.bg;
      if (under.has(el)) return under.get(el);
      const cs = getComputedStyle(el);
      const image = cs.backgroundImage;
      let c = image === "none" ? parse(cs.backgroundColor) : image.indexOf("url(") < 0 ? parse((image.match(/rgba?[(][^)]*[)]/) || [""])[0]) : [0, 0, 0, -1];
      c = c && c[3] < 0 ? null : c && c[3] >= 0.5 ? c : backOf(el.parentNode);
      under.set(el, c);
      return c;
    };
    const todo = [];
    const weigh = (el, ink, back, name) => {
      if (!ink || !back || !ink[3] || ratio(mix(back, ink, ink[3]), back) >= 4.5) return;
      const up = lum(back) < 0.18;
      const goals = gray(ink) ? [T.text, T.bg, up ? [255, 255, 255] : [0, 0, 0]] : [up ? [255, 255, 255] : [0, 0, 0]];
      let best = goals[goals.length - 1];
      search: for (const goal of goals)
        for (let t = 0.2; t <= 1; t += 0.2) {
          const c = mix(ink, goal, t);
          if (ratio(c, back) < 4.5) continue;
          best = c;
          break search;
        }
      todo.push([el, "rgb(" + best.join(", ") + ")", name]);
    };
    const list = document.body.querySelectorAll("*");
    for (let at = 0; at < list.length && at < 4000; at++) {
      const el = list[at];
      if (el.ownerSVGElement !== undefined || !el.style) continue;
      let text = ["INPUT", "TEXTAREA", "SELECT"].indexOf(el.tagName) >= 0;
      for (let node = el.firstChild; node && !text; node = node.nextSibling) text = node.nodeType === 3 && !!node.data.trim();
      if (!text) continue;
      weigh(el, parse(getComputedStyle(el).color), backOf(el), "color");
    }
    // A label in a drawing, on the shape under it.
    const labels = document.body.querySelectorAll("svg text");
    for (let at = 0; at < labels.length && at < 500; at++) {
      const el = labels[at], box = el.getBoundingClientRect();
      let back = null;
      for (const hit of box.width ? document.elementsFromPoint(box.left + box.width / 2, box.top + box.height / 2) : []) {
        if (hit === el || hit.parentNode === el) continue;
        const shape = hit.ownerSVGElement ? parse(getComputedStyle(hit).fill) : backOf(hit);
        if (hit.ownerSVGElement && !(shape && shape[3] >= 0.5)) continue;
        back = shape;
        break;
      }
      weigh(el, parse(getComputedStyle(el).fill), back, "fill");
    }
    for (const [el, color, name] of todo) {
      const was = [el.style.getPropertyValue(name), el.style.getPropertyPriority(name)];
      el.style.setProperty(name, color, "important");
      fixed.set(el, [was[0], was[1], el.style.getPropertyValue(name), name]);
    }
  };
  const translate = () => {
    const start = performance.now();
    const change = dirty || look.textContent !== lookText;
    if (look.textContent !== lookText) {
      lookText = look.textContent;
      const base = getComputedStyle(root);
      const read = name => parse(base.getPropertyValue("--cz-" + name).trim());
      const mark = base.getPropertyValue("--cz-theme").trim();
      T = mark ? {bg: read("bg"), surface: read("surface"), line: read("line"), text: read("text"), muted: read("muted"), chosen: mark === "2"} : null;
      if (T && !(T.bg && T.surface && T.line && T.text && T.muted)) T = null;
      if (T) T.dark = lightOf(T.bg) < lightOf(T.text);
      gen++;
      memo.clear();
      dirty = true;
    }
    if (page < 0 && T) first();
    if (dirty) unfix();
    const on = () => !!T && (T.chosen || !design());
    const was = on(), had = fonts.size;
    all(was);
    if (on() !== was || fonts.size !== had) {
      gen++;
      all(on());
    }
    // Colors change at once, also where the page animates them.
    const still = change && moves && look.sheet;
    if (still) look.sheet.insertRule("*,*::before,*::after{transition:none!important}", 0);
    if (dirty && on()) readable();
    dirty = false;
    if (still) {
      root.offsetHeight;
      look.sheet.deleteRule(0);
    }
    if (change)
      try {
        performance.clearMeasures("cz-look");
        performance.measure("cz-look", {start, end: performance.now()});
      } catch (e) {}
  };
  let timer = 0, ran = 0, told = "", must = false, pad = 0, shrunk = -1;
  const watch = new MutationObserver(() => {
    dirty = true;
    ask();
  });
  const measure = () => {
    timer = 0;
    ran = Date.now();
    const body = document.body;
    if (!body || !innerWidth || !innerHeight || document.readyState === "loading") return;
    translate();
    watch.takeRecords();
    const view = document.scrollingElement || root;
    const room = view.clientHeight;
    let want = view.scrollHeight;
    if (want > room + 1) {
      if (room === shrunk) pad = Math.min(200, want - room);
      shrunk = -1;
    } else {
      shrunk = -1;
      const box = getComputedStyle(body);
      let low = 0;
      const range = document.createRange();
      for (let node = body.firstChild, n = 0; node && n < 2000; node = node.nextSibling, n++) {
        if (node.nodeType === 3 && node.data.trim()) range.selectNodeContents(node);
        else if (node.nodeType !== 1) continue;
        low = Math.max(low, (node.nodeType === 1 ? node : range).getBoundingClientRect().bottom);
      }
      want = Math.ceil(low + view.scrollTop + pad + ["marginBottom", "paddingBottom", "borderBottomWidth"].reduce((sum, name) => sum + (parseFloat(box[name]) || 0), 0));
      if (room - want < 24) want = room;
      else shrunk = want;
    }
    const say = {want: want + innerHeight - room, at: innerHeight, wide: view.scrollWidth > view.clientWidth + 1, own: design(), colors: colors || design(), scheme};
    const key = JSON.stringify(say);
    if (key === told && !must) return;
    told = key;
    must = false;
    send(say);
  };
  const ask = force => {
    must = must || force === true;
    if (!timer) timer = later(measure, Math.max(0, 100 - (Date.now() - ran)));
  };
  port1.onmessage = ({data}) => {
    if (!data) return;
    if (typeof data.css === "string") look.textContent = data.css;
    if (typeof data.fit === "boolean") root.toggleAttribute("data-cz-fit", data.fit);
    ask(true);
  };
  root.toggleAttribute("data-cz-fit", true);
  window.addEventListener("resize", () => ask(true));
  for (const name of ["load", "toggle", "transitionend", "animationend"]) window.addEventListener(name, ask, true);
  document.addEventListener("DOMContentLoaded", ask);
  if (window.ResizeObserver) new ResizeObserver(ask).observe(root);
  watch.observe(root, {subtree: true, childList: true, attributes: true, characterData: true});
  if (document.fonts) document.fonts.ready.then(ask);
})();`;

/** Parse before prepending the policy so a comment or quoted attribute cannot swallow it. `look` is the text of the style our script keeps up to date. */
export function sandboxSrcdoc(html: string, look = ""): string {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const meta = doc.createElement("meta");
  meta.setAttribute("http-equiv", "Content-Security-Policy");
  meta.setAttribute("content", WEBPAGE_CSP);
  // The reader's look: first in the page, so the page's own styles come after it.
  const style = doc.createElement("style");
  // A style's text is written out as it is, so one that could end the style is left out whole.
  style.textContent = look.includes("<") ? "" : look;
  const script = doc.createElement("script");
  script.textContent = LINK_SCRIPT;
  doc.head.prepend(meta, style, script);
  const doctype = doc.doctype ? "<!DOCTYPE html>" : "";
  return doctype + doc.documentElement.outerHTML;
}

/** Hand the page to the host's empty frame document, once, when that document says it is ready. */
export function sendPage(ctx: Ctx, frame: HTMLIFrameElement, html: string): void {
  const host = ctx.doc.defaultView;
  if (!host) return;
  const ready = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-ready") return;
    host.removeEventListener("message", ready);
    // An opaque origin can only be addressed with "*"; the source check above names the frame.
    frame.contentWindow.postMessage(html, "*");
  };
  host.addEventListener("message", ready);
  ctx.cleanups.push(() => host.removeEventListener("message", ready));
}

/**
 * Accept one port from this frame, never an open request on the public message listener. A text on it is a link the
 * reader tapped; anything else is what our script reports of the page (`say`). Returns the way to send to that script;
 * what is sent before the port is there goes out when it comes.
 */
export function connectPage(ctx: Ctx, frame: HTMLIFrameElement, say?: (data: unknown) => void): (message: object) => void {
  const host = ctx.doc.defaultView;
  if (!host) return () => undefined;
  let port: MessagePort | undefined;
  let waiting: object[] = [];
  const connect = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-links") return;
    port = event.ports[0];
    if (!port) return;
    host.removeEventListener("message", connect);
    port.onmessage = ({ data }: MessageEvent<unknown>) => {
      if (typeof data !== "string") {
        if (frame.isConnected) say?.(data);
        return;
      }
      if (frame.isConnected && host.navigator.userActivation?.isActive && isWebUrl(data)) openLink(ctx, new URL(data).href);
    };
    for (const message of waiting) port.postMessage(message);
    waiting = [];
  };
  host.addEventListener("message", connect);
  ctx.cleanups.push(() => {
    host.removeEventListener("message", connect);
    port?.close();
  });
  return (message) => {
    if (port) port.postMessage(message);
    else waiting = [...waiting.slice(-8), message];
  };
}
