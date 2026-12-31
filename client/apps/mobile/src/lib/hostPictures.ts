/** The host page's part for opened pictures and videos: what the viewer asks of the page and the app while one is open. */
export const PICTURES_SCRIPT = `
  // Pictures and videos open over the page, which then fills the screen. The app saves files, hands them on, writes the
  // comments and has the Back key; an older viewer doesn't know any of this and opens a picture's link.
  var PICTURE = ".cz-over";
  var closePicture = null;
  var commented = null;
  function openedOn(postId, comments) {
    var host = {
      mount: root,
      onOpen: function (on) { setFull(on ? root.querySelector(PICTURE) : null); },
      back: function (close) {
        closePicture = close;
        return function () { closePicture = null; };
      },
      save: function (file) { return ask("saveFile", file.sha256); },
      send: function (file) { return ask("sendFile", file.sha256); }
    };
    if (comments) host.comment = function (spot) {
      return new Promise(function (resolve) {
        commented = resolve;
        send({ type: "spot", postId: postId, spot: spot });
      });
    };
    return host;
  }
  // Swap just the picture, keeping the page, open viewer, zoom and pins in place.
  function drawingFor(post, o) {
    function make() { return V.drawing(post, themeNow() === "dark", opts.resolveFile); }
    var picture = V.drawing && make();
    // A viewer kept from before drawings can still show the PNG.
    if (!picture) return post.attachments.slice(0, 1);
    var id = picture.attachments[0].file.sha256;
    var turn = 0;
    o.resolveFile = picture.resolveFile;
    redrawPictures.push(function () {
      var mine = ++turn;
      var next = make();
      Promise.all([picture.resolveFile(id), next.resolveFile(id)]).then(function (urls) {
        if (mine !== turn) { next.close(); return; }
        root.querySelectorAll("img").forEach(function (img) {
          if (img.src === urls[0]) img.src = urls[1];
        });
        picture.close();
        picture = next;
        o.resolveFile = picture.resolveFile;
      }, next.close);
    });
    cleanups.push(function () { turn++; picture.close(); });
    return picture.attachments;
  }
  // A picture in a post's text opens among the others there; one inside a link stays the link's.
  function opensIn(pictures, postId, img, a) {
    if (!V.opensPicture || img.closest("a")) return;
    var nth = pictures.push({ file: a.file, el: img, caption: img.alt, attachment: a.index }) - 1;
    V.opensPicture(img, img.alt || a.file.name, function () { viewers[postId].openFiles(pictures, nth); });
  }
  function placePicture(pictures, postId, img, a) {
    var sha = a.file.sha256;
    if (a.file.width && a.file.height) {
      img.setAttribute("width", a.file.width);
      img.setAttribute("height", a.file.height);
      // WebKit keeps no height for a picture without an address.
      img.style.aspectRatio = a.file.width + "/" + a.file.height;
    }
    opensIn(pictures, postId, img, a);
    // Once it is there its own size counts; without a link it keeps no place.
    var drop = function () {
      img.removeAttribute("width");
      img.removeAttribute("height");
      img.style.aspectRatio = "";
    };
    img.addEventListener("load", drop);
    opts.resolveFile(sha).then(function (url) { img.setAttribute("src", url); }, drop);
  }
  // A filled note names its files by name, where a space is "%20".
  function fileOf(img, attachments) {
    var name = img.getAttribute("data-file") || img.getAttribute("src") || "";
    try { name = decodeURIComponent(name); } catch (e) {}
    return attachments.find(function (a) { return a.file && (a.file.name === name || "cadenza-file:" + a.file.sha256 === name); });
  }
  function namedInNotes(attachments) {
    var note = document.createElement("template");
    attachments.forEach(function (a) {
      if (a.template === "note") ((a.data && a.data.slots) || []).forEach(function (slot) { note.innerHTML += (slot.value && slot.value.html) || ""; });
    });
    return Array.from(note.content.querySelectorAll("img"), function (img) { return fileOf(img, attachments); })
      .filter(function (a) { return a && a.file.type.indexOf("image/") === 0; });
  }
  function placeInNotes(box, post, named) {
    var pictures = [];
    box.querySelectorAll('[data-template="note"] img').forEach(function (img) {
      var a = fileOf(img, post.attachments);
      if (!a) return;
      img.removeAttribute("src");
      // No picture of a drawing is here: its file stays below.
      if (named.indexOf(a) < 0) img.remove();
      else placePicture(pictures, post.id, img, a);
    });
  }`;
