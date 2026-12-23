import { OpenLinkForm, type OpenLinkFormProps } from "./OpenLinkForm.tsx";

/** /open?url=…: Open a link as a page, for links that arrive from outside the app. */
export default function OpenLinkPage(form: OpenLinkFormProps) {
  return (
    <div className="pg">
      <h1>Open a link</h1>
      <OpenLinkForm {...form} />
    </div>
  );
}
