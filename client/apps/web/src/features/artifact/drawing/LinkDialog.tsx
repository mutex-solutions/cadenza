// Asks before a link inside a drawing leaves the page.
import { S } from "@cadenza/strings";
import { Dialog } from "../ui/Dialog.tsx";

const text = S.drawing;

export function LinkDialog({ url, close }: { url: string; close: () => void }) {
  return (
    <Dialog title={text.link} onClose={close}>
      <p className="draw-address">{url}</p>
      <p className="cz-hint">{text.leaves}</p>
      <div className="draw-actions">
        <button className="cz-btn" data-autofocus onClick={close}>
          {text.cancel}
        </button>
        <a className="cz-btn primary" href={url} target="_blank" rel="noopener noreferrer" onClick={close}>
          {text.open}
        </a>
      </div>
    </Dialog>
  );
}
