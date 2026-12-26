import { LeaveSheet } from "../../shared/LeaveSheet";
import { PeopleSheet } from "./PeopleSheet";
import type { Member } from "./useMembership";

interface Props {
  source: string;
  artifact: Member & { id: string; title: string };
  open: "people" | "leave" | null;
  onOpen: (sheet: "leave" | null) => void;
  onChanged: (agents?: boolean) => void;
  onLeft: () => void;
}

/** The sheets of somebody else's artifact: who can see it, and leaving it. */
export function MemberSheets({ source, artifact, open, onOpen, onChanged, onLeft }: Props) {
  return (
    <>
      <PeopleSheet
        member={artifact}
        onChanged={onChanged}
        visible={open === "people"}
        onLeave={() => onOpen("leave")}
        onClose={() => onOpen(null)}
      />
      <LeaveSheet source={source} artifact={open === "leave" ? artifact : null} onClose={() => onOpen(null)} onLeft={onLeft} />
    </>
  );
}
