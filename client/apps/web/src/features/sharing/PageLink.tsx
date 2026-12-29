/** The address of a copy's page, as the source that holds it said: a link only when it is the address of such a page. */
import { linkOpened } from "@cadenza/app-state";

export function PageLink({ link }: { link: string }) {
  const page = linkOpened(link);
  return (
    <small className="mono">
      {page ? (
        <a href={page.url} target="_blank" rel="noopener noreferrer">
          {link}
        </a>
      ) : (
        link
      )}
    </small>
  );
}
