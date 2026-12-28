// Keep agent pages in an opaque frame. A srcdoc inherits the host CSP, so a host that pins its scripts gives the page its own frame document.

export const WEBPAGE_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:";

// Run before any page code so only this handler holds the port. A bare # in a srcdoc would resolve against the host URL.
// Besides links it reports how tall the page is, and takes the reader's theme as variables in the one style before it.
// It changes nothing of the page. No backslash and no backtick in it: the server pins its hash.
// The height is the scroll height while something sticks out, else where the document ends, so a page can get shorter
// too; "pad" is the last margin that only the scroll height counts, for a document that is as tall as its window.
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
    if (href.startsWith("#")) {
      location.href = location.href.split("#")[0] + href;
      // The frame does not scroll: the app brings the place into view, told only how far down it is.
      let to = null;
      try {
        const id = decodeURIComponent(href.slice(1));
        to = document.getElementById(id) || document.getElementsByName(id)[0];
      } catch (e) {}
      if (event.isTrusted && (to || href === "#" || href.toLowerCase() === "#top")) send({to: to ? Math.round(to.getBoundingClientRect().top) : 0});
    } else if (event.isTrusted) send(href);
  });
  if (!look || look.tagName !== "STYLE") return;
  // A layer over the whole window (a pop-up) needs a window: such a page scrolls inside its place. Read, never changed.
  let veil = false, dirty = true;
  const covers = style => {
    if (style.getPropertyValue("position") !== "fixed") return false;
    const at = name => parseFloat(style.getPropertyValue(name)) === 0;
    const whole = name => ["100%", "100vw", "100vh", "100dvh"].indexOf(style.getPropertyValue(name)) >= 0;
    return at("top") && at("left") && ((at("right") && at("bottom")) || (whole("width") && whole("height")));
  };
  const rulesOf = rules => {
    for (let at = 0; at < rules.length && at < 20000 && !veil; at++) {
      if (rules[at].style && covers(rules[at].style)) veil = true;
      if (rules[at].cssRules) rulesOf(rules[at].cssRules);
    }
  };
  const scan = () => {
    dirty = false;
    for (const sheet of [...document.styleSheets, ...(document.adoptedStyleSheets || [])]) {
      try {
        rulesOf(sheet.cssRules);
      } catch (e) {}
    }
    const marked = root.querySelectorAll("[style]");
    for (let at = 0; at < marked.length && at < 20000 && !veil; at++) if (covers(marked[at].style)) veil = true;
  };
  let timer = 0, ran = 0, told = "", must = false, pad = 0, shrunk = "", tight = "", back = 0, loose = 0, stood = null, before = null;
  const watch = new MutationObserver(list => {
    if (list.some(one => one.type !== "characterData")) dirty = true;
    ask();
  });
  const measure = () => {
    timer = 0;
    ran = Date.now();
    const body = document.body;
    if (!body || !innerWidth || !innerHeight || document.readyState === "loading") return;
    if (dirty && !veil) scan();
    watch.takeRecords();
    const view = document.scrollingElement || root;
    const room = view.clientHeight;
    // The height we asked for last, at this width: only there does what sticks out tell the last margin.
    const here = room + "x" + innerWidth;
    let want = view.scrollHeight, snug = false;
    // A body that ends at the same place in a frame of another height has a height of its own, which counts.
    const edge = body.getBoundingClientRect().bottom + view.scrollTop + (parseFloat(getComputedStyle(body).marginBottom) || 0);
    if (!stood || stood[0] !== room) {
      before = stood;
      stood = [room, edge];
    } else stood[1] = edge;
    const box = getComputedStyle(body);
    const rim = names => names.reduce((sum, name) => sum + (parseFloat(box[name]) || 0), 0);
    // A body one window tall (it asks for that height, or what it holds does) sticks out by what is around it alone:
    // nothing is missing, and the page keeps its place.
    const tall = body.getBoundingClientRect().height - innerHeight;
    const inner = rim(["paddingTop", "paddingBottom", "borderTopWidth", "borderBottomWidth"]);
    const asks = (Math.abs(tall) < 1 || Math.abs(tall - inner) < 1) && want <= edge + 1;
    if (want > room + 1 && asks && want - room < 200) {
      shrunk = "";
      want = room;
      snug = true;
    } else if (want > room + 1) {
      if (here === shrunk) pad = Math.min(200, want - room);
      shrunk = "";
    } else {
      shrunk = "";
      let low = 0;
      const range = document.createRange();
      for (let node = body.firstChild, n = 0; node && n < 2000; node = node.nextSibling, n++) {
        if (node.nodeType === 3 && node.data.trim()) range.selectNodeContents(node);
        else if (node.nodeType !== 1) continue;
        low = Math.max(low, (node.nodeType === 1 ? node : range).getBoundingClientRect().bottom);
      }
      want = Math.ceil(low + view.scrollTop + pad + rim(["marginBottom", "paddingBottom", "borderBottomWidth"]));
      if (before && Math.abs(before[1] - edge) < 1) want = Math.max(want, Math.ceil(edge));
      // A document shorter than its frame ends where its last margin ends, which no box inside it tells.
      const end = root.getBoundingClientRect().bottom + view.scrollTop;
      // One that is shorter again in a frame made just as tall as it was follows its frame: it gets its place back.
      if (here === tight && end < room - 1) loose = back;
      if (end < room - 1) want = Math.max(want, Math.ceil(end));
      const exact = end < room - 1 && !loose;
      tight = "";
      // Where the end can't be told (a document as tall as its window, or one that follows its frame), a page a
      // little shorter than its frame keeps it, and says so: it is no screen of its own.
      if (loose > room) want = loose;
      else if (room - want < (exact ? 2 : 24)) {
        snug = room - want >= 2;
        want = room;
      } else {
        shrunk = want + "x" + innerWidth;
        if (exact && room - want < 24) {
          tight = shrunk;
          back = room;
        }
      }
    }
    const say = {want: want + innerHeight - room, at: innerHeight, wide: view.scrollWidth > view.clientWidth + 1, snug, veil};
    const key = JSON.stringify(say);
    if (key === told && !must) return;
    told = key;
    must = false;
    send(say);
  };
  const ask = force => {
    must = must || force === true;
    if (timer && force !== true) return;
    clearTimeout(timer);
    timer = later(measure, Math.max(0, 100 - (Date.now() - ran)));
  };
  port1.onmessage = ({data}) => {
    if (!data) return;
    if (data.here) return send(data);
    if (data.pictures) {
      const install = () => {
        for (const item of data.pictures) {
          const url = URL.createObjectURL(item.blob);
          for (const img of document.querySelectorAll("img[data-cz-file]")) {
            const key = img.getAttribute("data-cz-file");
            if (key === item.name || key === item.sha256) img.src = url;
          }
        }
      };
      if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", install);
      else install();
    }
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

/** Parse before prepending the policy so a comment or quoted attribute cannot swallow it. `look` is the text of the style our script keeps up to date: the reader's theme as variables. */
export function sandboxSrcdoc(html: string, look = "", staticBlock = false): string {
  const doc = new DOMParser().parseFromString(html, "text/html");
  // None of these shows anything. A frame that may run our script would also follow a refresh, away from the block.
  // A hint to connect is no request, so no policy stops it, and WebKit follows it.
  for (const el of doc.querySelectorAll("link")) if (/preconnect|dns-prefetch/i.test(el.getAttribute("rel") ?? "")) el.remove();
  if (staticBlock) for (const el of doc.querySelectorAll("meta,base,link,noscript")) el.remove();
  const meta = doc.createElement("meta");
  meta.setAttribute("http-equiv", "Content-Security-Policy");
  meta.setAttribute("content", WEBPAGE_CSP);
  // First in the page, so the page's own styles come after it.
  const style = doc.createElement("style");
  // A style's text is written out as it is, so one that could end the style is left out whole.
  style.textContent = look.includes("<") ? "" : look;
  const script = doc.createElement("script");
  script.textContent = LINK_SCRIPT;
  doc.head.prepend(meta, style, script);
  if (staticBlock) {
    // Apply only after our bridge: it still measures the block and accepts pictures.
    const stop = doc.createElement("meta");
    stop.httpEquiv = "Content-Security-Policy";
    stop.content = "script-src 'none'";
    script.after(stop);
  }
  const doctype = doc.doctype ? "<!DOCTYPE html>" : "";
  return doctype + doc.documentElement.outerHTML;
}
