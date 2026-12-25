// Another look for the viewer page while it is open: light or dark, colours and type change in place, so the reader keeps
// the page, the place, Contents and what they opened. Only charts and diagrams hold their colours and are drawn again.

/** Part of the host page's script (hostHtml.ts), which gives it part. */
export const LOOK_SCRIPT = `
  function themeNow() { return document.documentElement.getAttribute("data-theme"); }
  // The app's light or dark can differ from the phone's, and a diagram asks the window for it.
  var media = window.matchMedia;
  window.matchMedia = function (query) {
    if (!/prefers-color-scheme/.test(query)) return media.call(window, query);
    return { matches: /dark/.test(query) === (themeNow() === "dark"), media: query, addEventListener: function () {}, removeEventListener: function () {} };
  };
  // Every chart and diagram drawn so far, with how to draw it again.
  var drawings = [];
  var drawers = {};
  function drawer(name) {
    if (!drawers[name]) {
      drawers[name] = part(name);
      drawers[name].catch(function () { drawers[name] = null; });
    }
    return drawers[name];
  }
  function drawnWith(name, method) {
    return function () {
      return drawer(name).then(function () {
        var m = {};
        m[method] = function (el) {
          var args = arguments;
          var d = { name: name, el: el, draw: function () { return drawer(name).then(function (now) { return now[method].apply(now, args); }); } };
          drawings.push(d);
          d.work = d.draw();
          // The viewer shows the source instead: nothing to draw again.
          d.work.catch(function () { d.el = null; });
          return d.work;
        };
        return m;
      });
    };
  }
  // The viewer breaks web addresses for the diagram code with a character nobody sees, and takes it out of the words
  // after its own drawing only (diagramSource.ts). Not out of a style: the browser would load the address.
  function plainWords(el) {
    var words = document.createTreeWalker(el, 4);
    while (words.nextNode()) {
      var node = words.currentNode;
      if (node.parentElement.localName !== "style") node.nodeValue = node.nodeValue.replace(/\\u2060/g, "");
    }
  }
  function drawAgain(d) {
    d.waits = false;
    d.work = d.work.then(function () {
      var el = d.el;
      if (!el || !el.isConnected) return;
      var before = el.querySelector("svg");
      var width = before ? before.style.minWidth : "";
      // Its room stays while it is empty, or the page would move.
      el.style.minHeight = el.offsetHeight + "px";
      function done() {
        var svg = el.querySelector("svg");
        if (svg && width) svg.style.minWidth = width;
        if (d.name === "diagram") plainWords(el);
        el.style.minHeight = "";
      }
      return d.draw().then(done, done);
    }, function () {});
  }
  // One in a folded part or on another page has no width yet: it waits until it shows.
  function whenShown(d) {
    if (!d.el || d.waits) return;
    d.waits = true;
    if (!window.IntersectionObserver) { drawAgain(d); return; }
    var io = new IntersectionObserver(function (entries) {
      if (!entries.some(function (e) { return e.isIntersecting; })) return;
      io.disconnect();
      drawAgain(d);
    });
    io.observe(d.el);
  }
  function look(theme, css) {
    var other = theme !== themeNow();
    document.documentElement.setAttribute("data-theme", theme);
    document.getElementById("look").textContent = css;
    var had = drawers.diagram;
    // The diagram code takes light or dark once, when it first draws: it is loaded anew, or stays when it can't be.
    if (other && had) drawers.diagram = had.then(function () {
      delete window.CadenzaViewerLazy.diagram;
      return part("diagram");
    }).catch(function () { return had; });
    drawings.forEach(whenShown);
  }
`;
