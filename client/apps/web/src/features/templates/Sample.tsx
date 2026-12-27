// How a template or block looks when it is filled: on a card, on its own page and before a pasted one is saved.
import { useEffect, useMemo, useState } from "react";
import type { CatalogEntry, CatalogItem } from "@cadenza/app-transport/api";
import { isBuiltinBlock, partsOfEntry } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { blockOfTemplate, type Definition } from "./fields.ts";
import { CardFrame, Frame } from "./Frame.tsx";
import { partsOf } from "./sketch.ts";
import { Sketch } from "./Sketch.tsx";
import { useSeen } from "./useSeen.ts";

/** The small picture of a card. Nothing is drawn before the card is on the screen. */
export function CardSample({ entry, title }: { entry: CatalogEntry; title: string }) {
  const [box, seen] = useSeen();
  return (
    <div className="sample-card" ref={box} inert>
      {seen && <Picture entry={entry} title={title} />}
    </div>
  );
}

function Picture({ entry, title }: { entry: CatalogEntry; title: string }) {
  const parts = useMemo(() => partsOfEntry(entry), [entry]);
  if (parts.length) return <Sketch parts={parts} small />;
  if (entry.html) return <CardFrame html={entry.html} title={title} />;
  return (
    <div className="excerpt">
      {entry.use_for && <strong>{entry.use_for}</strong>}
      <i />
      <i />
      <i />
    </div>
  );
}

interface Props {
  /** A custom block's own page as the server filled it. */
  html?: string;
  title: string;
  name?: string;
  definition: Definition;
  /** The blocks of which a template keeps an earlier version, as the pages made from it do. */
  kept?: CatalogItem["blocks"];
}

/** The sample in full. */
export function Sample({ html, title, name, definition, kept }: Props) {
  const blocks = useBlocks(definition, kept);
  if (definition.fields && html) return <Frame html={html} title={title} />;
  return <Sketch parts={partsOf(definition, name)} blocks={blocks} />;
}

/** The custom blocks a template is made of. One that can't be read is drawn from its values. */
function useBlocks(definition: Definition, kept: CatalogItem["blocks"]): Record<string, Definition> {
  const { client } = useServices();
  const [blocks, add] = useState<Record<string, Definition>>({});
  useEffect(() => {
    let live = true;
    const names = new Set((definition.slots ?? []).map((s) => s.block).filter((b) => !isBuiltinBlock(b)));
    for (const name of names) {
      void blockOfTemplate(client, name, kept).then(
        (block) => {
          if (live && block.html) add((all) => ({ ...all, [name]: block }));
        },
        () => undefined,
      );
    }
    return () => {
      live = false;
    };
  }, [client, definition, kept]);
  return blocks;
}
