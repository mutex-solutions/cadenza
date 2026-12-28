/** Decorations on the host's prose only. No HTML from a name and no account data in a tap. */
// Not the whole package: the browser tests load this file by itself, and Node 24.23 stops at the package.
import { mentionPattern, wordGoesOn } from "@cadenza/app-state/mentionPattern";
export const MENTIONS_SCRIPT = String.raw`
  var mentions = {};
  var changes = new MutationObserver(function () { lightMentions(root); });
  function setMentions(names) {
    changes.disconnect();
    mentions = names;
    root.querySelectorAll("button.cz-mention").forEach(function (b) { b.replaceWith(b.textContent); });
    lightMentions(root);
  }
  // As on the web (lightNames.ts): the reader sees @ma and a bold i as @mai.
  var inline = "a,abbr,b,cite,code,del,em,font,i,ins,kbd,mark,q,s,samp,small,span,strike,strong,sub,sup,tt,u,var,wbr";
  function goesOn(at) {
    var seen = "";
    while (at) {
      while (at && !at.nextSibling) at = at.parentElement && at.parentElement.matches(inline) ? at.parentElement : null;
      at = at && at.nextSibling;
      while (at && at.nodeType === 1 && at.matches(inline) && at.firstChild) at = at.firstChild;
      if (at && at.nodeType === 1 && !at.matches(inline)) return at.matches("img");
      if (at && at.nodeType === 3) seen += at.data;
      if (/[^-._]/.test(seen)) break;
    }
    return /${wordGoesOn}/u.test(seen);
  }
  function lightMentions(box) {
    if (!Object.keys(mentions).length) return;
    changes.disconnect();
    var tree = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
    var nodes = [], node;
    while ((node = tree.nextNode())) {
      var el = node.parentElement;
      if (node.data.includes("@") && el.closest('.cz-host-summary,[data-block="text"] .cz-md,[data-block="table"] .cz-table :is(th,td)') && !el.closest("a,button,code,pre,.cz-table-file,[hidden]")) nodes.push(node);
    }
    nodes.forEach(function (n) {
      var text = n.data, start = 0, parts = document.createDocumentFragment();
      var re = /${mentionPattern}/gu;
      var m;
      while ((m = re.exec(text))) {
        var handle = m[1];
        if (!handle || !Object.prototype.hasOwnProperty.call(mentions,handle)) continue;
        var end = re.lastIndex;
        if (end === text.length && goesOn(n)) continue;
        var b = document.createElement("button");
        b.className = "cz-mention" + (mentions[handle] === "invited" ? " waiting" : "");
        b.textContent = "@" + handle;
        b.onclick = function (e) { e.stopPropagation(); send({type:"mention",handle:e.currentTarget.textContent.slice(1)}); };
        parts.append(text.slice(start,end-handle.length-1),b);
        start = end;
      }
      if (start) { parts.append(text.slice(start)); n.replaceWith(parts); }
    });
    changes.observe(root,{childList:true,subtree:true});
  }
`;
