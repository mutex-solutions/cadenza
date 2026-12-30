// A source's recent templates first. Browse searches all groups, never the fields somebody filled.
import { useEffect, useState } from "react";
import { View } from "react-native";
import { sourceWords, entryName, groupName, namesakes, textHas, type Source } from "@cadenza/app-state";
import type { CatalogEntry, CatalogList } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useApp, errorText } from "../../context";
import { Sheet } from "../../ui/Sheet";
import { Note } from "../../ui/Note";
import { Chip } from "../../ui/Chip";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { SectionLabel } from "../../ui/SectionLabel";
import { useLargeText } from "../../ui/useLargeText";
import { SourcePicker } from "../sources/SourcePicker";
import { PageForm } from "./PageForm";
import { TemplateCard } from "./TemplateCard";

const filters = ["All", "Yours", "Built in", "Templates", "Blocks"];

export function TemplateSheet(props: { places: Source[]; onSource: (id: string) => void; onClose: () => void }) {
  const { sources } = useShell();
  const { client, sourceId } = useApp();
  // Two cards beside each other have no room for large words.
  const wide = useLargeText();
  const [catalog, setCatalog] = useState<CatalogList>();
  const [error, setError] = useState("");
  const [browse, setBrowse] = useState(false);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("All");
  const [picked, setPicked] = useState<CatalogEntry>();
  useEffect(() => {
    let live = true;
    void client.call("catalog").then(
      (result) => {
        if (live) setCatalog(result);
      },
      (e: unknown) => {
        if (live) setError(errorText(e));
      },
    );
    return () => {
      live = false;
    };
  }, [client]);
  const place = props.places.find((s) => s.id === sourceId);
  const source = place && sourceWords(sources.list, place);
  if (picked) return <PageForm entry={picked} source={source} onBack={() => setPicked(undefined)} onClose={props.onClose} />;
  const alike = new Set([...namesakes(catalog?.items ?? [])].map((e) => `${e.kind}/${e.name}`));
  const groups = new Map<string, CatalogEntry[]>();
  for (const item of browse ? (catalog?.items ?? []) : (catalog?.recent ?? [])) {
    if (browse) {
      if (!textHas(`${entryName(item)} ${item.name} ${item.use_for}`, query)) continue;
      if (
        filter !== "All" &&
        filter !== (item.source === "builtin" ? "Built in" : "Yours") &&
        filter !== (item.kind === "block" ? "Blocks" : "Templates")
      )
        continue;
    }
    const group = browse ? groupName(item.group) : "Recent";
    if (!groups.has(group)) groups.set(group, []);
    groups.get(group)?.push(item);
  }
  return (
    <Sheet
      visible
      title={browse ? "Browse" : "From a template"}
      screen={browse ? "browse" : "recent"}
      onBack={browse ? () => setBrowse(false) : undefined}
      onClose={props.onClose}
    >
      <SourcePicker label="To" sources={props.places} value={sourceId} onChange={props.onSource} />
      {browse ? (
        <>
          <Field label="Search templates and blocks" value={query} onChangeText={setQuery} />
          <View style={{ flexDirection: "row", flexWrap: "wrap", gap: 8 }}>
            {filters.map((f) => (
              <Chip key={f} accessibilityLabel={f} label={f} pressed={filter === f} onPress={() => setFilter(f)} />
            ))}
          </View>
        </>
      ) : (
        <Button title="Browse all" onPress={() => setBrowse(true)} />
      )}
      {error ? (
        <Note tone="error">{error}</Note>
      ) : !catalog ? (
        <Note>Loading…</Note>
      ) : !groups.size ? (
        <Note>{browse ? "No matches" : "Nothing used yet"}</Note>
      ) : null}
      {Array.from(groups, ([group, items]) => (
        <View key={group} style={{ gap: 8 }}>
          <SectionLabel>{group}</SectionLabel>
          <View style={{ flexDirection: "row", flexWrap: "wrap", justifyContent: "space-between", rowGap: 10 }}>
            {items.map((item) => (
              <TemplateCard
                key={item.kind + item.name}
                entry={item}
                wide={wide}
                alike={alike.has(`${item.kind}/${item.name}`)}
                onPick={setPicked}
              />
            ))}
          </View>
        </View>
      ))}
    </Sheet>
  );
}
