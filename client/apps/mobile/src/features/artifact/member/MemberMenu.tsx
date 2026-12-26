import { leaveWords } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { CellGroup } from "../../../ui/CellGroup";
import { SheetItem } from "../../../ui/SheetItem";
import { StarItem } from "../StarItem";

/** The ⋯ menu of somebody else's artifact: only its owner shares, exports, unpublishes or archives it. */
export function MemberMenu(props: {
  id: string;
  /** Undefined where you can only view, and where nobody reads it. */
  onReply?: () => void;
  /** Undefined where its text is not yours to change. */
  onEdit?: () => void;
  onComment?: () => void;
  /** Opens what was said about it, where you can't reply. */
  onRead?: () => void;
  /** Undefined until it is known whose it is. */
  onPeople?: () => void;
  onLeave?: () => void;
  onClose: () => void;
}) {
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <CellGroup>
      {props.onEdit ? <SheetItem icon="canvas" label="Edit canvas" testID="menu-edit-canvas" onPress={run(props.onEdit)} /> : null}
      {props.onReply ? <SheetItem icon="pen" label={S.menu.reply} onPress={run(props.onReply)} /> : null}
      {props.onRead ? <SheetItem icon="pen" label={S.member.said} testID="menu-said" onPress={run(props.onRead)} /> : null}
      {props.onComment ? (
        <SheetItem icon="pen" label="Comment on a part" hint="Tap a block or a spot" testID="menu-comment" onPress={run(props.onComment)} />
      ) : null}
      {props.onPeople ? <SheetItem icon="users" label={S.member.people} testID="menu-people" onPress={run(props.onPeople)} /> : null}
      <StarItem id={props.id} onPick={props.onClose} />
      {props.onLeave ? (
        <SheetItem
          icon="x"
          label={leaveWords.action}
          hint="You can't open it any more"
          danger
          testID="menu-leave"
          onPress={run(props.onLeave)}
        />
      ) : null}
    </CellGroup>
  );
}
