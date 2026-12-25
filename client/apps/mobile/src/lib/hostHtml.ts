// The page the viewer WebView loads. It is given as an HTML string with
// baseUrl = the server, so "/viewer/viewer.js" (the shared viewer, served by
// the Cadenza server next to the web app) loads from the server; once the
// phone has kept a copy, the page carries that instead and draws without the
// server. The viewer's parts (charts, diagrams), file links and the text of
// kept files are asked from the app over the bridge. The page holds no login
// token.

import { safeJson } from "./bridge";
import { LOOK_SCRIPT } from "./hostLook";
import { PICTURES_SCRIPT } from "./hostPictures";
import { SIDEWAYS_SCRIPT } from "./hostSideways";
import { QUESTIONS_CSS, QUESTIONS_SCRIPT } from "./hostQuestions";

/** The app's colours the page draws with, so it matches the screen around it. */
interface HostColors {
  bg: string;
  surface: string;
  line: string;
  text: string;
  text2: string;
  muted: string;
  /** Quiet text on a tinted card. */
  mutedOnFill: string;
  accent: string;
  good: string;
  bad: string;
  warn: string;
  /** Three more colours for charts and diagrams. */
  a1: string;
  a2: string;
  a3: string;
}

interface LookOptions {
  theme: "light" | "dark";
  colors?: HostColors;
  /** The reader's type from Settings → Font and Text size; the defaults when not given. */
  type?: HostType;
}

/** What the page starts with. Its look can change later without loading it again (hostLook). */
export interface HostOptions extends LookOptions {
  /** The Cadenza server, e.g. "https://cadenza.example.com". */
  serverUrl: string;
  /**
   * A secret the bridge adds to every message. Agent pages run in frames
   * inside the host page and can post to the app too; only the host page's
   * script knows the key, so the app ignores everything else.
   */
  key: string;
  /** Where the server's files are besides the server itself (lib/fileOrigins). */
  fileOrigins?: readonly string[];
  /** The viewer's script as the phone kept it; without it the page loads the script from the server. */
  viewerJs?: string;
}

/** The reading type: the Text size scale and the font pair's families. */
interface HostType {
  scale: number;
  sans: string;
  mono: string;
}

const DEFAULT_TYPE: HostType = { scale: 1, sans: "", mono: "" };

/** A family name safe inside a CSS string: the bundled names are letters, digits and spaces. */
const family = (name: string) => name.replace(/[^A-Za-z0-9 ]/g, "").trim();

const px = (n: number, scale: number) => `${Math.round(n * scale * 10) / 10}px`;

/**
 * The host page's Content-Security-Policy.
 *
 * Agent webpages are drawn by the viewer in `<iframe sandbox="allow-scripts"
 * srcdoc>`. A srcdoc frame inherits this policy on top of its own injected
 * one (default-src 'none'…), and the stricter of the two wins. So this policy
 * must allow inline scripts and data:/blob: media, or agent pages break; the
 * agent page's own policy still blocks every network request. No nonce is
 * used, because a nonce would turn 'unsafe-inline' off for those frames.
 * Pictures and video load only from the server and where its files are, as in
 * the web app.
 * @internal Exported for its tests.
 */
export function hostCsp(fileOrigins: readonly string[] = []): string {
  const files = ["'self'", "data:", "blob:", ...fileOrigins].join(" ");
  return [
    "default-src 'none'",
    "script-src 'self' 'unsafe-inline'",
    "style-src 'self' 'unsafe-inline'",
    `img-src ${files}`,
    `media-src ${files}`,
    "font-src 'self' data:",
    // data: for a kept page or text file, which the viewer reads with fetch.
    "connect-src 'self' https: data:",
    "frame-src 'self' about: data: blob:",
    "base-uri 'none'",
    "form-action 'none'",
  ].join("; ");
}

/** The bridge script: window.__cz, called by the app with injectJavaScript. */
const BRIDGE = `
(function () {
  var KEY = __CZ_KEY__;
  var RN = window.ReactNativeWebView;
  function send(m) { m.k = KEY; if (RN) RN.postMessage(JSON.stringify(m)); }
  var root = document.getElementById("posts");
  var viewers = {};
  var summaryTables = [];

  // Only what Markdown makes, as the web's safeHtml: the page never trusts a server's HTML.
  var TAGS = "p br hr h1 h2 h3 h4 h5 h6 em strong del s code pre blockquote ul ol li a img table thead tbody tr th td input span div sup sub".split(" ");
  var DROP = "script style iframe frame frameset object embed template noscript svg math form textarea select button link meta base title head".split(" ");
  var ATTRS = { a: ["href", "title"], img: ["src", "alt", "title"], ol: ["start"], th: ["align"], td: ["align"], input: ["type", "checked", "disabled"], code: ["class"] };
  function safeUrl(url, img) {
    var u = String(url).trim();
    var m = /^([a-z][a-z0-9+.-]*):/i.exec(u);
    if (!m) return u.indexOf("//") !== 0;
    var scheme = m[1].toLowerCase();
    if (scheme === "https" || scheme === "http") return true;
    return img ? scheme === "cadenza-file" || scheme === "blob" || /^data:image\\/(png|gif|jpe?g|webp);/i.test(u) : scheme === "mailto";
  }
  function clean(el) {
    var kids = Array.prototype.slice.call(el.children);
    kids.forEach(function (child) {
      var tag = child.tagName.toLowerCase();
      if (DROP.indexOf(tag) >= 0) { child.remove(); return; }
      clean(child);
      if (TAGS.indexOf(tag) < 0) { child.replaceWith.apply(child, Array.prototype.slice.call(child.childNodes)); return; }
      // The server writes a column's alignment as a style, which is never kept.
      var align = (tag === "th" || tag === "td") && /^text-align:\\s*(left|center|right);?$/.exec(child.getAttribute("style") || "");
      if (align) child.setAttribute("align", align[1]);
      var keep = ATTRS[tag] || [];
      Array.prototype.slice.call(child.attributes).forEach(function (a) {
        var ok = keep.indexOf(a.name) >= 0 &&
          ((a.name !== "href" && a.name !== "src") || safeUrl(a.value, tag === "img")) &&
          (a.name !== "class" || /^language-[\\w-]+$/.test(a.value));
        if (!ok) child.removeAttribute(a.name);
      });
      var src = tag === "img" && child.getAttribute("src");
      if (src && src.indexOf("cadenza-file:") === 0) {
        child.removeAttribute("src");
        child.setAttribute("data-file", src.slice(13));
      }
      if (tag === "input") {
        if (child.getAttribute("type") !== "checkbox") child.remove();
        else child.setAttribute("aria-label", child.hasAttribute("checked") ? "Done" : "To do");
      }
    });
  }
  function safeHtml(html) {
    var t = document.createElement("template");
    t.innerHTML = html;
    clean(t.content);
    return t.innerHTML;
  }
  var pending = {};
  var nextId = 1;
  var V = window.CadenzaViewer;
  if (V && V.injectStyles) V.injectStyles();
  // The viewer's parts come from the app, which keeps them; the server's address is the way back when it has none.
  var parts = {};
  function lazy(name) { return (window.CadenzaViewerLazy || {})[name]; }
  function fromServer(name, resolve, reject) {
    var s = document.createElement("script");
    s.src = "/viewer/viewer-" + name + ".js";
    s.onload = function () { if (lazy(name)) resolve(lazy(name)); else reject(new Error(name + " did not load")); };
    s.onerror = function () { s.remove(); reject(new Error(name + " did not load")); };
    document.head.appendChild(s);
  }
  function part(name) {
    if (lazy(name)) return Promise.resolve(lazy(name));
    return new Promise(function (resolve, reject) {
      parts[name] = function (text) {
        delete parts[name];
        if (typeof text !== "string") { fromServer(name, resolve, reject); return; }
        var s = document.createElement("script");
        s.text = text;
        document.head.appendChild(s);
        if (lazy(name)) resolve(lazy(name)); else fromServer(name, resolve, reject);
      };
      send({ type: "part", name: name });
    });
  }
${LOOK_SCRIPT}
  if (V && V.setLazyLoaders) V.setLazyLoaders({ chart: drawnWith("chart", "renderChart"), diagram: drawnWith("diagram", "renderDiagram"), pages: function () { return part("pages"); }, inpage: function () { return part("inpage"); }, media: function () { return part("media"); } });
  // The app's scroll view scrolls the page, not this view: it says where the screen's top is, and scrolls when asked.
  var screenTop = 0;
  function pagesOf(postId, at) {
    return {
      at: at,
      // The app shows Contents and the arrows above its scroll view, where they stay on screen.
      ownBar: true,
      onMove: function (m) { send({ type: "page", postId: postId, page: m.page, part: m.part || "", depth: m.depth, contents: !!m.contents }); whereNow(); },
      scroller: {
        top: function () { return screenTop; },
        by: function (dy) { measure(); send({ type: "scrollBy", px: Math.round(dy) }); whereNow(); }
      }
    };
  }
  function ask(type, sha256) {
    var id = nextId++;
    return new Promise(function (resolve, reject) {
      pending[id] = { resolve: resolve, reject: reject };
      send({ type: type, id: id, sha256: sha256 });
    });
  }
  var KEPT = "cadenza-kept:";
  var opts = {
    resolveFile: function (sha256) { return ask("resolve", sha256); },
    // The page can't read the phone's files: the text of a kept one comes from the app.
    fetchText: function (url, signal) {
      if (String(url).indexOf(KEPT) === 0) return ask("read", String(url).slice(KEPT.length));
      // A viewer from an older server may not have this method yet.
      if (V.fetchText) return V.fetchText(url, signal);
      return fetch(url).then(function (r) { return r.ok ? r.text() : Promise.reject(new Error(String(r.status))); });
    },
    openLink: function (url) { send({ type: "open", url: String(url) }); },
    onMarkerClick: function (id) { send({ type: "marker", id: String(id) }); }
  };
${PICTURES_SCRIPT}
${SIDEWAYS_SCRIPT}
  function clear() {
    for (var k in viewers) { try { viewers[k].destroy(); } catch (e) {} }
    summaryTables.forEach(function (cleanup) { cleanup(); });
    summaryTables = [];
    viewers = {};
    root.textContent = "";
    drawings = [];
  }
  // Until the posts are here the page is empty: its height would take the reader's place in the app's scroll view.
  var shown = false;
${QUESTIONS_SCRIPT}
  window.__cz = {
    // at: the place each paged post opens on, by its id. comments: somebody reads a comment on an opened picture.
    render: function (posts, at, comments) {
      shown = true;
      unfollow();
      clear();
      if (!V) {
        var p = document.createElement("p");
        p.className = "cz-host-error";
        p.textContent = "Couldn't load the viewer from the server. Check your connection and open the artifact again.";
        root.appendChild(p);
        send({ type: "error", message: "viewer not loaded" });
        return;
      }
      posts.forEach(function (post) {
        var sec = document.createElement("section");
        sec.className = "cz-host-post";
        sec.id = "post-" + post.id;
        if (post.summary_html) {
          var s = document.createElement("div");
          s.className = "cz-host-summary cz-md";
          s.innerHTML = safeHtml(post.summary_html);
          // A kept viewer from an older server may not have this method yet.
          var pictures = [];
          var cleanup = V.prepareMarkdownTables && V.prepareMarkdownTables(s, post.title);
          if (cleanup) summaryTables.push(cleanup);
          // A canvas image of one of its attached files comes as cadenza-file:<sha256>: fetch its link.
          s.querySelectorAll('img[data-file]').forEach(function (img) {
            var sha = img.getAttribute("data-file");
            var file = post.attachments.find(function (a) { return a.file && a.file.sha256 === sha; });
            if (!file || file.file.type.indexOf("image/") !== 0) { img.remove(); return; }
            if (file.file.width && file.file.height) {
              img.setAttribute("width", file.file.width);
              img.setAttribute("height", file.file.height);
            }
            opensIn(pictures, post.id, img, file);
            // Once it is there its own size counts; without a link it keeps no place.
            var drop = function () {
              img.removeAttribute("width");
              img.removeAttribute("height");
            };
            img.addEventListener("load", drop);
            opts.resolveFile(sha).then(function (url) { img.setAttribute("src", url); }, drop);
          });
          sec.appendChild(s);
        }
        var box = document.createElement("div");
        sec.appendChild(box);
        root.appendChild(sec);
        var o = {};
        for (var k in opts) o[k] = opts[k];
        o.pages = pagesOf(post.id, (at || {})[post.id]);
        o.media = openedOn(post.id, comments);
        try { viewers[post.id] = V.renderPost(box, post.attachments, o); }
        catch (e) { box.textContent = "This post could not be shown."; }
        placeQuestions(post.id);
      });
    },
    part: function (name, text) {
      if (parts[name]) parts[name](text);
    },
    resolved: function (id, answer) {
      var p = pending[id];
      if (!p) return;
      delete pending[id];
      if (typeof answer === "string") p.resolve(answer); else p.reject(new Error("file unavailable"));
    },
    pick: function (postId) {
      var v = viewers[postId];
      if (!v) { send({ type: "spot", postId: postId, spot: null }); return; }
      var el = document.getElementById("post-" + postId);
      if (el) el.scrollIntoView({ block: "start" });
      v.pickSpot().then(function (spot) {
        send({ type: "spot", postId: postId, spot: spot || null });
      }, function () { send({ type: "spot", postId: postId, spot: null }); });
    },
    cancelPick: function () {
      for (var k in viewers) { try { viewers[k].cancelPick(); } catch (e) {} }
    },
    markers: function (postId, list) {
      var v = viewers[postId];
      if (v) v.setMarkers(list);
    },
    look: look,
    scrolled: function (y) { screenTop = y; },
    openPage: function (postId, place, how) {
      unfollow();
      var v = viewers[postId];
      if (v && v.openPage) v.openPage(place, how);
    },
    pressPage: function (postId, what) {
      unfollow();
      var v = viewers[postId];
      if (v && v.pressPage) v.pressPage(what);
    },
    pageBack: function (postId) {
      unfollow();
      var v = viewers[postId];
      if (v && v.pageBack) v.pageBack();
    },
    questions: questions,
    where: whereQuestion,
    sideways: sideways,
    screen: function (px) { root.style.setProperty("--cz-screen", px + "px"); },
    // The comment asked for from an opened picture is written, or was left.
    commented: function () {
      if (commented) commented();
      commented = null;
    },
    leaveFullScreen: function () {
      if (closePicture) { closePicture(); return; }
      var b = root.querySelector(FULL + " .cz-fullscreen-btn");
      if (b) b.click();
    }
  };
  // Only the reader's own tap turns full screen on: an agent's page can neither reach the button nor sign a message.
  var FULL = ".cz-webpage.cz-fullscreen";
  var fullBox = null;
  function setFull(box) {
    if (box === fullBox) return;
    var was = fullBox;
    fullBox = box;
    root.classList.toggle("cz-host-full", !!box);
    send({ type: "fullscreen", on: !!box });
    if (box) return;
    // Attachments swiped sideways start over at the first one.
    var att = was.closest(".cz-attachment");
    if (att && att.parentNode) att.parentNode.scrollLeft = att.offsetLeft - att.parentNode.offsetLeft;
    measure();
  }
  // Before a link opens its page. Also without a touch: a screen reader only clicks.
  root.addEventListener("click", unfollow, true);
  root.addEventListener("click", function (e) {
    if (!e.isTrusted || !e.target.closest(".cz-fullscreen-btn")) return;
    var box = root.querySelector(FULL);
    if (box && !fullBox) setFull(box);
  });
  new MutationObserver(function () {
    if (fullBox && !root.querySelector(FULL + "," + PICTURE)) setFull(null);
  }).observe(root, { subtree: true, childList: true, attributes: true, attributeFilter: ["class"] });
  // The app shows the page inside its own scroll view: tell it how tall the page is, now and whenever it changes.
  var lastH = 0;
  function measure() {
    if (fullBox || !shown) return;
    tellPlaces();
    var h = Math.ceil(document.getElementById("posts").getBoundingClientRect().height);
    if (h !== lastH) { lastH = h; send({ type: "height", px: h }); whereNow(); }
  }
  if (window.ResizeObserver) new ResizeObserver(measure).observe(root);
  window.addEventListener("load", measure);
  setInterval(measure, 1000);
  send({ type: "ready" });
})();
`;

/** The widest a post's text runs. A web page may use the whole width. */
const READING_WIDTH = 780;
const SIDE = 16;

/**
 * The view is as tall as its content, so the viewer's vh sizes would follow the content they size. These come from the
 * app's window (--cz-screen) and leave room around a web page to scroll the screen by.
 */
const SIZES = [
  // A web page that is sized by its frame gets --cz-tall from the viewer; an older viewer's box gets it here.
  "#posts{--cz-tall:min(var(--cz-screen,640px)*.7,var(--cz-screen,640px) - 180px)}",
  "#posts .cz-webpage:not(.cz-fullscreen) .cz-frame-wrap{height:var(--cz-tall)}",
  "#posts .cz-video-wrap video,#posts .cz-code-body{max-height:var(--cz-tall)}",
  `@media (min-width:${READING_WIDTH + 2 * SIDE + 1}px){#posts .cz-webpage:not(.cz-fullscreen){margin-inline:calc((${READING_WIDTH + 2 * SIDE}px - 100vw)/2)}}`,
  // Older WebViews place a fixed box inside a size container, not on the whole view.
  "#posts.cz-host-full .cz-post{container-type:normal}",
];

/** The app's own colours (lib/palette) when none are given: Terminal · Cadenza. */
const COLORS: Record<"light" | "dark", HostColors> = {
  light: {
    bg: "#F4F4F5",
    surface: "#F8F8F9",
    line: "#DEDEE2",
    text: "#0C0C0E",
    text2: "#45454B",
    muted: "#6A6A72",
    mutedOnFill: "#3A3A3F",
    accent: "#5B3DF5",
    good: "#1B6E3F",
    bad: "#B3261E",
    warn: "#8A5700",
    a1: "#B4530B",
    a2: "#1B6E3F",
    a3: "#2563EB",
  },
  dark: {
    bg: "#09090B",
    surface: "#1E1E21",
    line: "#2F2F33",
    text: "#E9E9EE",
    text2: "#A6A6B0",
    muted: "#7E7E89",
    mutedOnFill: "#B3B3BC",
    accent: "#A594FF",
    good: "#59C48B",
    bad: "#F2766E",
    warn: "#E3A84E",
    a1: "#F0A35E",
    a2: "#59C48B",
    a3: "#7DA7FF",
  },
};

/**
 * The page's styles: the app's colours on the viewer's --cz-* variables, the
 * reading type (sans 17/27, at the reader's Text size and in their font) and
 * block labels ("[A] Summary").
 * @internal Exported for its tests.
 */
export function hostStyles(c: HostColors, theme: "light" | "dark", t: HostType = DEFAULT_TYPE): string {
  // The chosen fonts first; the system's when the WebView can't load them.
  const sans = family(t.sans) ? `"${family(t.sans)}",` : "";
  const mono = family(t.mono) ? `"${family(t.mono)}",` : "";
  return [
    `html,body{margin:0;background:${c.bg};color:${c.text};font:${px(17, t.scale)}/${px(27, t.scale)} ${sans}system-ui,-apple-system,sans-serif;color-scheme:${theme};-webkit-text-size-adjust:100%}`,
    `#posts{padding:10px ${SIDE}px 24px;max-width:${READING_WIDTH}px;margin:0 auto;--cz-bg:${c.bg};--cz-surface:${c.surface};--cz-line:${c.line};--cz-text:${c.text};--cz-muted:${c.muted};--cz-muted-on-fill:${c.mutedOnFill};--cz-accent:${c.accent};--cz-good:${c.good};--cz-bad:${c.bad};--cz-warn:${c.warn};--cz-a1:${c.a1};--cz-a2:${c.a2};--cz-a3:${c.a3};--cz-radius:10px;--cz-u:${px(1, Math.max(1, t.scale))};--cz-mono:${mono}ui-monospace,monospace}`,
    ".cz-host-post{margin:0;counter-reset:blk}",
    // The viewer's Markdown rules take their colours from its root, which a summary stands outside of.
    `.cz-host-summary{color:${c.text};margin:22px 0 4px;--_line:${c.line};--_surface:${c.surface};--_muted:${c.muted};--_accent:${c.accent};--_mono:var(--cz-mono)}`,
    ".cz-host-summary p{margin:0 0 10px}",
    ".cz-host-summary :is(p,li,h1,h2,h3,h4,h5,h6,th,td){unicode-bidi:plaintext}",
    ".cz-host-summary img{max-width:100%;height:auto;border-radius:10px;display:block}",
    `.cz-host-error{color:${c.muted}}`,
    "#posts .cz-pickbar{display:none}",
    "#posts .cz-slot{counter-increment:blk;margin:26px 0 0}",
    `#posts .cz-slot>h3{font:600 ${px(15, t.scale)}/${px(24, t.scale)} ${mono}ui-monospace,Menlo,monospace;color:${c.text};margin:0 0 12px;gap:10px}`,
    `#posts .cz-slot>h3::before{content:"[" counter(blk,upper-alpha) "]";content:"[" counter(blk,upper-alpha) "]" / "";font:600 ${px(12, t.scale)}/${px(24, t.scale)} ${mono}ui-monospace,Menlo,monospace;color:${c.text2};margin-right:2px}`,
    // A paged post names its parts by heading alone, and a folded heading is a button as wide as the line.
    "#posts .cz-paged .cz-slot>h3::before{display:none}",
    "#posts .cz-fold{font:inherit;color:inherit}",
    `.cz-md{font-size:${px(17, t.scale)};line-height:${px(27, t.scale)}}`,
    ...SIZES,
    ...QUESTIONS_CSS,
  ].join("\n");
}

/** The tag that brings the viewer in. A kept copy runs as the text of a new script element, so it needs no escaping for HTML. */
function viewerTag(js: string | undefined): string {
  if (js === undefined) return '<script src="/viewer/viewer.js"></script>';
  return `<script>(function(){var s=document.createElement("script");s.text=${safeJson(js)};document.head.appendChild(s);})();</script>`;
}

/** The page's look as __cz.look takes it: light or dark, and its styles. */
export function hostLook(o: LookOptions): { theme: "light" | "dark"; css: string } {
  const theme = o.theme === "dark" ? "dark" : "light";
  return { theme, css: hostStyles(o.colors ?? COLORS[theme], theme, o.type) };
}

export function buildHostHtml(o: HostOptions): string {
  const look = hostLook(o);
  return `<!doctype html>
<html lang="en" data-theme="${look.theme}">
<head>
<meta http-equiv="Content-Security-Policy" content="${hostCsp(o.fileOrigins)}">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="referrer" content="no-referrer">
<style id="look">
${look.css}
</style>
</head>
<body>
<main id="posts"></main>
${viewerTag(o.viewerJs)}
<script>${BRIDGE.replace("__CZ_KEY__", () => safeJson(o.key))}</script>
</body>
</html>`;
}
