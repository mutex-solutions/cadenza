// In place of React Native's IntersectionObserver, MutationObserver and ResizeObserver (metro/leaveOut.js). They stay
// undefined, as they are when the native app's setting for them is off.
export default function setUpNothing() {}
