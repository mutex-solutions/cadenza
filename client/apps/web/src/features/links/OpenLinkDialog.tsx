import { Dialog } from "@cadenza/ui-web";
import { OpenLinkForm, type OpenLinkFormProps } from "./OpenLinkForm.tsx";

/** + → Open a link: paste a Cadenza link someone sent you, over the screen you are on. */
export function OpenLinkDialog({ onClose, onDone, ...form }: OpenLinkFormProps & { onClose: () => void }) {
  return (
    <Dialog title="Open a link" onClose={onClose}>
      <OpenLinkForm {...form} onDone={onDone ?? onClose} />
    </Dialog>
  );
}
