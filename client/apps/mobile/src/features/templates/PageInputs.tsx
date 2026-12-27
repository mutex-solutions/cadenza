// A block, a template or one row of a list. Keep incomplete numbers as typed until preview or Create.
import { View } from "react-native";
import { emptyCells } from "@cadenza/app-state";
import { Checkbox } from "../../ui/Checkbox";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";
import { CellsInput } from "./CellsInput";
import { FILES, isCells, type Answers, type PageField } from "./pageFields";

export function PageInputs(props: {
  fields: PageField[];
  answers: Answers;
  change: (a: Answers) => void;
  upload: (photo: boolean, done: (file: Answers[string]) => void) => void;
}) {
  return (
    <>
      {props.fields.map((field) => {
        const { type, name, hint, max } = field;
        const label = field.label || name.replaceAll("_", " ").replace(/^./, (c) => c.toUpperCase());
        const value = Object.hasOwn(props.answers, name) ? props.answers[name] : undefined;
        const set = (v: Answers[string]) => props.change({ ...props.answers, [name]: v });
        const group = type === "group" || type === "compare";
        const rows = Array.isArray(value) ? value : group ? [{}] : [];
        const file = FILES.includes(type);
        const cells = type === "table" || type === "chart";
        const choice = type === "choice";
        const nested = !!field.fields;
        const lines = type === "lines";
        return (
          <View key={name} style={{ gap: 6 }}>
            {nested || choice || file || cells ? <SectionLabel inSheet>{label}</SectionLabel> : null}
            {hint || field.required ? <Note>{[hint, field.required ? "Required" : ""].filter(Boolean).join(" · ")}</Note> : null}
            {nested ? (
              <>
                {rows.map((row, i) => (
                  <View key={i} style={{ paddingLeft: 12, gap: 8 }}>
                    <PageInputs
                      {...props}
                      fields={field.fields ?? []}
                      answers={row}
                      change={(next) => set(rows.map((x, j) => (i === j ? next : x)))}
                    />
                    {!group ? (
                      <Button size="small" title={`Remove ${label} ${i + 1}`} onPress={() => set(rows.filter((_, j) => i !== j))} />
                    ) : null}
                  </View>
                ))}
                {!group && rows.length < (max || 100) ? <Button title={`Add ${label}`} onPress={() => set([...rows, {}])} /> : null}
              </>
            ) : cells ? (
              <CellsInput cells={isCells(value) ? value : emptyCells(type)} max={max} change={set} />
            ) : type === "check" ? (
              <Checkbox label={label} checked={value === "yes"} onChange={(checked) => set(checked ? "yes" : "no")} />
            ) : choice ? (
              field.choices?.map((option) => (
                <SheetItem
                  key={option}
                  label={option}
                  kind="radio"
                  checked={option === value}
                  onPress={() => set(value === option ? undefined : option)}
                />
              ))
            ) : file ? (
              value && typeof value === "object" && !Array.isArray(value) && !isCells(value) ? (
                <Button title={`Remove ${value.name}`} onPress={() => set(undefined)} />
              ) : (
                <Button title={`Choose ${label}`} onPress={() => props.upload(type === "picture" || type === "image", set)} />
              )
            ) : (
              <Field
                label={label}
                value={typeof value === "string" ? value : ""}
                onChangeText={set}
                maxLength={lines ? undefined : max || undefined}
                multiline={!["number", "date", "text", "link"].includes(type)}
                keyboardType={type === "number" ? "numbers-and-punctuation" : type === "link" ? "url" : "default"}
                placeholder={type === "date" ? "YYYY-MM-DD" : lines ? "One per line" : undefined}
              />
            )}
          </View>
        );
      })}
    </>
  );
}
