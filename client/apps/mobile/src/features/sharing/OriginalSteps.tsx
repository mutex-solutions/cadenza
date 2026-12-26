/** What the Share sheet shows one or more taps behind its tab Share. */
import { accessLabel, type LinkMaker, type SharingWatch, type ShareChoices } from "@cadenza/app-state";
import type { ArtifactSharing, SentCopy, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button } from "../../ui/Button";
import { useLibrary } from "../../app/shell";
import type { BeforeFirst } from "./FirstShareCard";
import { NewShareLink } from "./NewShareLink";
import { OneShared } from "./OneShared";
import { OneShareLink } from "./OneShareLink";
import { linkOf, personOf, type OriginalStep } from "./originalSteps";
import { RemoveShared } from "./RemoveShared";
import { ShareChoicesForm } from "./ShareChoicesForm";
import { AskShareLink, ChangeShareLink } from "./ShareLinkSteps";
import { ShareLinksList } from "./ShareLinksList";
import { WhoCanSee } from "./WhoCanSee";

export function OriginalSteps(props: {
  id: string;
  step: OriginalStep;
  sharing: ArtifactSharing;
  copies: readonly SentCopy[];
  closed: string;
  before: BeforeFirst;
  kind?: string;
  onLook: () => void;
  maker: LinkMaker;
  choices: ShareChoices;
  /** Also with Done and nothing changed: then it is for somebody else. */
  onChoose: (choices: ShareChoices) => void;
  onPerson: SharingWatch["putPerson"];
  onPut: (link: ShareLink) => void;
  onChanged: () => void;
  onStep: (step: OriginalStep) => void;
  /** steps: how many to go back. */
  onBack: (steps?: number) => void;
  onMade: (link: ShareLink) => void;
  onPages: () => void;
  onCopies: () => void;
  onAgents?: () => void;
}) {
  const { id, step, sharing, closed, onStep, onPut, onChanged } = props;
  const back = () => props.onBack();
  const row = useLibrary()
    .libs.flatMap((l) => l.items)
    .find((x) => x.id === id);
  const person = personOf(step, sharing);
  const link = linkOf(step, sharing);
  switch (step.at) {
    case "choices":
      return (
        <>
          <ShareChoicesForm value={props.choices} onChange={props.onChoose} />
          <Button
            title={S.shareOriginal.done}
            kind="primary"
            onPress={() => {
              props.onChoose(props.choices);
              back();
            }}
            testID="share-choices-done"
          />
        </>
      );
    case "who":
      return <WhoCanSee {...props} agents={row ? accessLabel(row, "agents") : ""} />;
    case "links":
    case "new-link":
      if (step.at === "links" || closed) return <ShareLinksList closed={closed} sharing={sharing} onStep={onStep} onChanged={onChanged} />;
      return (
        <NewShareLink
          before={props.before}
          kind={props.kind}
          onLook={props.onLook}
          id={id}
          maker={props.maker}
          onMade={props.onMade}
          onChanged={onChanged}
        />
      );
    case "person":
      return person ? (
        <OneShared onPerson={props.onPerson} id={id} person={person} links={sharing.links} onStep={onStep} onChanged={onChanged} />
      ) : null;
    case "remove":
      return person ? (
        <RemoveShared id={id} person={person} links={sharing.links} onChanged={onChanged} onDone={() => props.onBack(2)} onCancel={back} />
      ) : null;
    case "link":
      return link ? <OneShareLink link={link} sharing={sharing} onPut={onPut} onStep={onStep} onChanged={onChanged} /> : null;
    case "link-change":
      return link ? <ChangeShareLink link={link} sharing={sharing} onPut={onPut} onChanged={onChanged} onBack={back} /> : null;
    case "link-address":
      return link ? <AskShareLink kind="address" {...{ link, sharing, onPut, onChanged }} onDone={back} onBack={back} /> : null;
    case "link-delete":
      return link ? (
        <AskShareLink kind="delete" {...{ link, sharing, onPut, onChanged }} onDone={() => props.onBack(2)} onBack={back} />
      ) : null;
  }
}
