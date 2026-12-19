// A stand-in for one Settings section in the screens' tests: it shows only
// its title, since each section has its own tests.
import { Text } from "../ui/Text";

/** The module `{ [name]: Section }` with Section drawing its title. */
export function sectionStub(name: string) {
  return { [name]: (p: { title: string }) => <Text>{p.title}</Text> };
}
