import { useState } from "react";
import { typedAddress } from "@cadenza/app-state/web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "../sources/useSources.ts";
import { OpenLinkDialog } from "./OpenLinkDialog.tsx";
import "./links.css";

/** Under the library search, when an address was typed or pasted there: open the link, or add its server as a source. */
export default function SearchAddress({ q }: { q: string }) {
  const { library, sources } = useServices();
  const st = useSources();
  const [opening, setOpening] = useState(false);
  const typed = typedAddress(q);
  if (!typed) return null;
  const known = typed.host === location.host || st.sources.some((v) => v.source.id === typed.host);
  const addable = st.enabled && !known;
  if (!typed.link && !addable) return null;
  return (
    <div className="addr-hint">
      {typed.link && (
        <button type="button" className="linkbtn" onClick={() => setOpening(true)}>
          Open this link
        </button>
      )}
      {addable && (
        <button type="button" className="linkbtn" onClick={() => sources.setAdding(true, typed.server)}>
          Add {typed.host} as a source
        </button>
      )}
      {opening && (
        <OpenLinkDialog
          initial={q}
          start
          onClose={() => setOpening(false)}
          onDone={() => {
            setOpening(false);
            library.setFilters((f) => ({ ...f, q: "" }));
          }}
        />
      )}
    </div>
  );
}
