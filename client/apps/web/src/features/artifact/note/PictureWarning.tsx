// Keep the names available beside the save status without taking focus from the text.
import { useLayoutEffect, useRef, useState } from "react";
import { noteWords } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";

export function PictureWarning({ error }: { error: unknown }) {
  const [shown, setShown] = useState(false);
  const details = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  // The save message can wrap too. Both the sticky tools and the caret must clear the whole header.
  useLayoutEffect(() => {
    const header = strip.current?.parentElement;
    const page = header?.parentElement;
    if (!header || !page || typeof ResizeObserver !== "function") return;
    const measure = () => page.style.setProperty("--note-top", `${header.offsetHeight}px`);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(header);
    return () => {
      observer.disconnect();
      page.style.removeProperty("--note-top");
    };
  }, []);
  return (
    <div className="cz-note-strip cz-picture-warning" ref={strip}>
      <span>
        <span className="cz-picture-kind">Pictures · </span>Not added
      </span>
      <button
        type="button"
        className="cz-link"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
        onKeyDown={(event) => {
          // WebKit can scroll the page instead of the names. Keep the keys on Show while it is open.
          const box = details.current;
          if (!shown || !box || box.scrollHeight <= box.clientHeight) return;
          const step = box.clientHeight / 2;
          switch (event.key) {
            case "ArrowDown":
              box.scrollTop += step;
              break;
            case "ArrowUp":
              box.scrollTop -= step;
              break;
            case "Home":
              box.scrollTop = 0;
              break;
            case "End":
              box.scrollTop = box.scrollHeight;
              break;
            default:
              return;
          }
          event.preventDefault();
        }}
      >
        {shown ? "Hide" : noteWords.show}
      </button>
      <div className={shown ? "cz-picture-details" : "sr-only"} ref={details}>
        <ErrorText error={error} />
      </div>
    </div>
  );
}
