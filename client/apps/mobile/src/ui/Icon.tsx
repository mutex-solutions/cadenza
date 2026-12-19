import Svg, { Circle, Path, Rect } from "react-native-svg";
import { useTheme } from "../theme";
import { ICONS, type IconName } from "./icons";

/**
 * A stroke icon from the mock's set (24-unit grid, 1.75 stroke, round caps),
 * hidden from screen readers: the control around it carries the label.
 */
export function Icon(props: { name: IconName; size?: number; color?: string; strokeWidth?: number; fill?: string }) {
  const { colors } = useTheme();
  const color = props.color ?? colors.text;
  const size = props.size ?? 22;
  return (
    <Svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill={props.fill ?? "none"}
      stroke={color}
      strokeWidth={props.strokeWidth ?? 1.75}
      strokeLinecap="round"
      strokeLinejoin="round"
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {ICONS[props.name].map((s, i) => {
        if (s.t === "p") return <Path key={i} d={s.d} />;
        if (s.t === "c") return <Circle key={i} cx={s.cx} cy={s.cy} r={s.r} fill={s.fill ? color : undefined} />;
        return <Rect key={i} x={s.x} y={s.y} width={s.w} height={s.h} rx={s.rx} />;
      })}
    </Svg>
  );
}

/** Cadenza's mark, the fermata: an arc over a dot (the mock's FERM). */
export function FermataIcon(props: { size?: number; color?: string }) {
  const { colors } = useTheme();
  const color = props.color ?? colors.text;
  const size = props.size ?? 15;
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
      <Path d="M3 15a9 9 0 0 1 18 0" fill="none" stroke={color} strokeWidth={2.6} strokeLinecap="round" />
      <Circle cx={12} cy={14.5} r={2.6} fill={color} />
    </Svg>
  );
}
