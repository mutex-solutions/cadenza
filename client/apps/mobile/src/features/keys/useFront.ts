import { useEffect, useRef, useState } from "react";
import { AppState, Platform } from "react-native";

// A phone that can't say yet is starting the app, in front.
const isAway = () => AppState.currentState === "background" || AppState.currentState === "inactive";

/**
 * Whether the app is in front, so that what stands on a page about keys can be covered before the phone keeps a picture
 * of it for its list of open apps. Android tells of that list only by the focus the window loses; iOS is "inactive" then.
 * gone, back: the app went to the background, and came from there. A question of the phone over the app is neither on iOS.
 */
export function useFront(on: { gone?: () => void; back?: () => void } = {}): boolean {
  const [front, setFront] = useState(() => !isAway());
  const latest = useRef(on);
  useEffect(() => {
    latest.current = on;
  });
  useEffect(() => {
    let away = AppState.currentState === "background";
    const subs = [
      AppState.addEventListener("change", (state) => {
        setFront(state === "active");
        if (state === "background" && !away) {
          away = true;
          latest.current.gone?.();
        } else if (state === "active" && away) {
          away = false;
          latest.current.back?.();
        }
      }),
    ];
    if (Platform.OS === "android")
      subs.push(
        AppState.addEventListener("blur", () => setFront(false)),
        AppState.addEventListener("focus", () => setFront(!isAway())),
      );
    // The app may have come to the front since this was drawn, before anybody listened.
    setFront(!isAway());
    return () => subs.forEach((sub) => sub.remove());
  }, []);
  return front;
}
