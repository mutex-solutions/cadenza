import { createContext, useContext, useLayoutEffect, useRef, useState } from "react";
import { Modal, Platform, StyleSheet, View, type ModalProps } from "react-native";
import { modalTurns, type Turn } from "../lib/modalTurns";

/** The sheet around this one. */
const Above = createContext<Turn | undefined>(undefined);

type Props = Omit<ModalProps, "visible" | "onDismiss" | "onRequestClose"> & {
  visible: boolean;
  onRequestClose: () => void;
  /** Closes it when iOS can't show it: a step inside it goes back with onRequestClose instead. */
  onClose: () => void;
  /** iOS only: it starts to open, which can be after visible says so. */
  onOpening?: () => void;
};

/**
 * React Native's Modal, for everything that lies over the app. On iOS it waits until what was there before has gone, and
 * VoiceOver's escape gesture (a Z with two fingers) does what Android's Back does.
 */
export function SheetModal({ onClose, onOpening, ...props }: Props) {
  return Platform.OS === "ios" ? <TurnModal {...props} onClose={onClose} onOpening={onOpening} /> : <Modal {...props} />;
}

function TurnModal({ visible, onClose, onOpening, onShow, children, ...props }: Props) {
  const above = useContext(Above);
  const [open, setOpen] = useState(false);
  // A Modal that iOS dropped keeps an invisible view over the app: another one takes its place.
  const [lost, setLost] = useState(0);
  const latest = useRef({ onClose, onOpening });
  latest.current = { onClose, onOpening };
  const [turn] = useState(() =>
    modalTurns.join({
      above,
      show(now) {
        if (now) latest.current.onOpening?.();
        setOpen(now);
      },
      lost: () => setLost((n) => n + 1),
      gaveUp: () => latest.current.onClose(),
    }),
  );
  useLayoutEffect(() => turn.want(visible), [turn, visible]);
  useLayoutEffect(() => turn.leave, [turn]);
  return (
    <Modal
      {...props}
      key={lost}
      visible={open}
      onShow={(e) => {
        turn.shown();
        onShow?.(e);
      }}
      onDismiss={turn.gone}
    >
      <Above.Provider value={turn}>
        <View collapsable={false} onAccessibilityEscape={props.onRequestClose} style={styles.whole}>
          {children}
        </View>
      </Above.Provider>
    </Modal>
  );
}

const styles = StyleSheet.create({ whole: { flex: 1 } });
