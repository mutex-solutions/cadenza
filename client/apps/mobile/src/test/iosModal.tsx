// React Native's Modal over iOS as it is: one screen moves at a time, nobody hears of one that was dropped, and one that
// leaves React's tree while it still slides up stays over the app, so that nothing opens any more. A test puts it in
// React Native's place: jest.mock("react-native/Libraries/Modal/Modal", () => jest.requireActual("<here>/test/iosModal")).
import { useEffect, useRef, useState, type ReactNode } from "react";

export const ANIMATION = 500;
/** What iOS shows, and what it was asked while something still moved: it drops that. */
export const ios = { moving: false, dropped: 0, dropNext: 0, stuck: 0, android: false };
export const freshIos = () => void Object.assign(ios, { moving: false, dropped: 0, dropNext: 0, stuck: 0, android: false });

export default function IosModal(props: { visible: boolean; onShow?: (e: unknown) => void; onDismiss?: () => void; children: ReactNode }) {
  const { visible } = props;
  const latest = useRef(props);
  latest.current = props;
  const there = useRef(false);
  const arriving = useRef(false);
  const [rendered, setRendered] = useState(false);
  const move = (done: () => void) => {
    if (ios.stuck || ios.moving || (ios.dropNext && ios.dropNext--)) return void ios.dropped++;
    ios.moving = true;
    arriving.current = visible;
    if (visible) setRendered(true);
    setTimeout(() => {
      ios.moving = false;
      arriving.current = false;
      done();
    }, ANIMATION);
  };
  useEffect(() => {
    if (visible) {
      move(() => {
        there.current = true;
        latest.current.onShow?.({});
      });
    } else if (there.current) {
      there.current = false;
      move(() => {
        setRendered(false);
        latest.current.onDismiss?.();
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a change of visible moves it
  }, [visible]);
  useEffect(
    () => () => {
      // iOS drops the order to go as well: what slid up stays, empty and over everything.
      if (arriving.current) ios.stuck++;
      else if (there.current) move(() => undefined);
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only leaving the tree moves it
    [],
  );
  return (ios.android ? visible : rendered) ? props.children : null;
}
