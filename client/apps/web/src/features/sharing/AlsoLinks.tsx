/** The line beside every Allow for reading: whoever may read it may also make public links to it. Not shown where agents can't. */
import { useEffect, useState } from "react";
import { agentPublishing, agentPublishWords, agentsPublished, onAgentsPublish } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

export function AlsoLinks({
  className,
  about,
}: {
  className: string;
  /** What is being allowed: one agent's request, one artifact, or many. */ about: keyof typeof agentPublishWords.alsoLinks;
}) {
  const { client } = useServices();
  const [on, setOn] = useState(() => agentsPublished(client));
  useEffect(() => {
    let live = true;
    void agentPublishing(client).then((p) => live && setOn(!!p?.on));
    const stop = onAgentsPublish(client, setOn);
    return () => {
      live = false;
      stop();
    };
  }, [client]);
  return on ? <p className={className}>{agentPublishWords.alsoLinks[about]}</p> : null;
}
