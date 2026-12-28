import type { Screen } from "../../lib/nav";
import { AboutPage } from "./AboutPage";
import { AppearancePage } from "./AppearancePage";
import { NotesPage } from "./NotesPage";
import { SyncPage } from "./SyncPage";

const PAGES = { appearance: AppearancePage, notes: NotesPage, sync: SyncPage, about: AboutPage };

/** One page of this phone's settings. */
export function PhonePage(props: { page: Extract<Screen, { name: "setting" }>["page"] }) {
  const Page = PAGES[props.page];
  return <Page />;
}
