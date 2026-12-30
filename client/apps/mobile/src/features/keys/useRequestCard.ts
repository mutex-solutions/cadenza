import { useEffect, useRef, useState } from "react";
import { firstCardView, RequestCard, type CardPhone, type CardView } from "@cadenza/app-state/keys/card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { useApp } from "../../context";
import { thisPhone } from "./phone";
import { tools } from "./tools";
import { useFront } from "./useFront";

/** One request on the screen: its state, and what a person can do with it. Another request starts with empty fields. */
export function useRequestCard(id: string): { view: CardView; card: RequestCard | undefined } {
  const { client } = useApp();
  const [view, setView] = useState(firstCardView);
  const [card, setCard] = useState<RequestCard>();
  const current = useRef<RequestCard>(undefined);
  /** The phone asks for its unlock, on some phones on a page of its own over the app: that is no leaving. */
  const asking = useRef(false);
  useEffect(() => {
    const phone: CardPhone = {
      hideScreen: () => thisPhone.hideScreen(),
      unlock: async (reason) => {
        asking.current = true;
        try {
          return await thisPhone.unlock(reason);
        } finally {
          asking.current = false;
        }
      },
    };
    const mine = new RequestCard({ client, id, tools, phone, reason: agentKeys.card.unlock, tell: setView });
    current.current = mine;
    setView(firstCardView);
    setCard(mine);
    void mine.open();
    return () => mine.close();
  }, [client, id]);
  const left = useRef(false);
  useFront({
    gone: () => {
      if (asking.current) return;
      left.current = true;
      current.current?.leave();
    },
    back: () => {
      if (left.current) current.current?.back();
      left.current = false;
    },
  });
  return { view, card };
}
