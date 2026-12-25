// Lists controls a screen reader can't use: no name (no label, no text inside), no role, or a button inside a
// pressable one or one read as a whole, which it can't focus unless the outer one offers it as an action.
import { screen } from "@testing-library/react-native";

const CONTROL_ROLES = new Set(["button", "link", "switch", "tab", "radio", "checkbox", "menuitem", "togglebutton", "imagebutton"]);

interface Host {
  type: unknown;
  props: Record<string, unknown>;
  children: (Host | string)[];
}

function text(node: Host | string): string {
  if (typeof node === "string") return node;
  if (node.props.accessibilityElementsHidden || node.props.importantForAccessibility === "no-hide-descendants") return "";
  return node.children.map(text).join("");
}

function describeNode(node: Host): string {
  const id = node.props.testID ? `#${String(node.props.testID)}` : "";
  return `${String(node.props.accessibilityRole ?? node.props.role ?? "pressable")}${id}`;
}

/** One entry per problem in what is rendered now; an empty list means a screen reader can use every control. */
export function screenReaderProblems(): string[] {
  const out: string[] = [];
  const walk = (node: Host | string, outer?: Host) => {
    if (typeof node === "string") return;
    const p = node.props;
    if (p.accessibilityElementsHidden || p.importantForAccessibility === "no-hide-descendants") return;
    const role = (p.accessibilityRole ?? p.role) as string | undefined;
    const control = (role && CONTROL_ROLES.has(role)) || (typeof (p.onPress ?? p.onClick) === "function" && p.accessible !== false);
    const host = control && typeof node.type === "string";
    if (host) {
      const name = (p.accessibilityLabel ?? p["aria-label"] ?? text(node)) as string;
      if (!name.trim()) out.push(describeNode(node));
      if (!role) out.push(`${describeNode(node)} has no role`);
      if (outer && !(outer.props.accessibilityActions as unknown[] | undefined)?.length) {
        out.push(`${describeNode(node)} inside ${describeNode(outer)}`);
      }
    }
    // Read as one: on iOS nothing inside can be reached, whatever its role.
    const one = host || (typeof node.type === "string" && p.accessible === true);
    for (const child of node.children) walk(child, one ? node : outer);
  };
  walk(screen.root as unknown as Host);
  return out;
}
