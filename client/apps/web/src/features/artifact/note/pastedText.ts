// Only supply missing text. Files, plain text (even empty) and links keep their normal paste handlers.
export function pastedText(data: DataTransfer): string | undefined {
  if (data.files.length || !data.types.includes("text/html") || data.types.includes("text/plain") || data.types.includes("text/uri-list")) {
    return undefined;
  }
  // Template contents stay inert: no pictures load and no pasted nodes enter the page.
  const template = document.createElement("template");
  template.innerHTML = data.getData("text/html");
  const parts: string[] = [];
  let gap = 0;
  function read(node: Node) {
    if (node.nodeType === Node.TEXT_NODE) {
      const text = node.textContent ?? "";
      if (gap && !text.trim()) return;
      parts.push("\n".repeat(gap), text);
      gap = 0;
      return;
    }
    const tag = node.nodeName.toLowerCase();
    if (["script", "style", "title", "noscript"].includes(tag)) return;
    if (tag === "br") {
      parts.push("\n");
      return;
    }
    const lines = tag === "p" ? 2 : /^(div|li|tr|h[1-6]|blockquote|pre|section|article)$/.test(tag) ? 1 : 0;
    gap = Math.max(gap, lines);
    node.childNodes.forEach(read);
    gap = Math.max(gap, lines);
  }
  read(template.content);
  return parts.join("").trim();
}
