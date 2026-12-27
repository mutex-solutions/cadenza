// The effective appearance, including changes while a page is open.
import { useState, useEffect } from "react";
function appTheme(): "light" | "dark" {
  return document.documentElement.getAttribute("data-mode") === "dark" ? "dark" : "light";
}

export function useAppTheme(): "light" | "dark" {
  const [theme, setTheme] = useState(appTheme);
  useEffect(() => {
    const watch = new MutationObserver(() => setTheme(appTheme()));
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode"] });
    return () => watch.disconnect();
  }, []);
  return theme;
}
