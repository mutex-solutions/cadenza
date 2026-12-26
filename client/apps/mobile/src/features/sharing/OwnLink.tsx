/** The artifact's own address, for its owner: the quiet last row of Share. */
import { ownLink, webUrl, type ShareSource } from "@cadenza/app-state";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { useCopyLink } from "./useCopyLink";

export function OwnLink({ id, here, query = "" }: { id: string; here: ShareSource; query?: string }) {
  const copyLink = useCopyLink();
  const { title, line } = ownLink(here);
  const link = webUrl({ kind: "artifact", origin: new URL(here.url).origin, id }) + query;
  return (
    <CellGroup>
      <Cell
        icon="lock"
        title={title}
        sub={line}
        right={
          <LinkButton
            label="Copy"
            accessibilityLabel={`Copy: ${title}`}
            onPress={() => void copyLink(link, "Personal link copied")}
            testID="share-copy-private"
          />
        }
      />
    </CellGroup>
  );
}
