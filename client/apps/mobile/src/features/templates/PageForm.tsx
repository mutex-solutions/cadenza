// Preview and Create use the same fields. Ignore answers for an earlier edit, even when they arrive last.
import { useEffect, useMemo, useState } from "react";
import { useWindowDimensions, View } from "react-native";
import { entryName, pageProblem, sharpChoice } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { uploadFiles } from "@cadenza/app-transport";
import type { CatalogEntry, PagePreview } from "@cadenza/app-transport/api";
import { notePrefs } from "../../native/notePrefs";
import { useShell } from "../../app/shell";
import { useApp, errorText } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { pickPhotos } from "../../native/photos";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { Sheet } from "../../ui/Sheet";
import { PostWebView } from "../artifact/PostWebView";
import { useWordsStore } from "../artifact/useWords";
import { uploadRetryId } from "../upload/uploads";
import { PageInputs } from "./PageInputs";
import { keepChosen, unsavedLink } from "./chosenFiles";
import { fitting, pageFields, pageData, type Answers, type PageField } from "./pageFields";

export function PageForm(props: { entry: CatalogEntry; source?: string; onClose: () => void; onBack: () => void }) {
  const { client, sourceId, serverUrl } = useApp();
  const { sources, nav } = useShell();
  const [fields, setFields] = useState<PageField[]>();
  const [answers, setAnswers] = useState<Answers>({});
  const [heading, setTitle] = useState("");
  const [tab, setTab] = useState("form");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<PagePreview>();
  const [problem, setProblem] = useState("");
  const [retry, setRetry] = useState(uploadRetryId);
  const template = props.entry.name;
  const { fontScale } = useWindowDimensions();
  const key = `page/${props.entry.kind}/${template}.form`;
  const kept = useWordsStore();
  // Whether this form began with what was filled in before it was left.
  const [before, setBefore] = useState(false);
  const input = useMemo(() => {
    if (!fields) return {};
    try {
      return { data: pageData(fields, answers) };
    } catch (e) {
      return { error: errorText(e) };
    }
  }, [fields, answers]);
  const ownTitle = fields?.some((f) => f.name === "title" && (f.type === "text" || f.type === "long"));
  const title = ownTitle ? String(answers.title ?? "") : heading;
  useEffect(() => {
    let live = true;
    void pageFields(client, props.entry).then(
      (f) => {
        if (!live) return;
        const { body: old, text: named, send_id: tried } = kept.read(key);
        if (old) {
          setAnswers(fitting(f, JSON.parse(old) as Answers));
          setTitle(named ?? "");
          // The same words under the same id find the page an earlier try made.
          if (tried) setRetry(tried);
          setBefore(true);
        }
        setFields(f);
      },
      (e: unknown) => {
        if (live) setError(errorText(e));
      },
    );
    return () => {
      live = false;
    };
  }, [client, props.entry, kept, key]);
  // Android's Back, a press beside the sheet and closing the app leave the words here.
  useEffect(() => {
    if (fields)
      kept.keep(
        key,
        heading || Object.values(answers).some(Boolean) ? { body: JSON.stringify(answers), text: heading, send_id: retry } : {},
      );
  }, [kept, key, fields, answers, heading, retry]);
  useEffect(() => {
    setPreview(undefined);
    setProblem("");
    if (!input.data) return;
    let live = true;
    async function draw() {
      try {
        const result = await client.call("page-preview", { body: { template, data: input.data } });
        if (live) setPreview(result);
      } catch (e) {
        if (live) setProblem(pageProblem(e));
      }
    }
    const timer = setTimeout(() => void draw(), 300);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [input, client, template]);
  async function run(action: () => Promise<void>, known?: string) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      setError(known || errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function create() {
    if (!input.data) return;
    const { artifact_id: id } = await client.call("page-new", {
      body: {
        template,
        data: input.data,
        title: title.trim(),
        retry_id: retry,
        rule: "owner",
        hidden: (await notePrefs.start()) === "owner",
      },
    });
    kept.keep(key, {});
    props.onClose();
    sources.library.returned(sourceId, id);
    nav({ type: "open", source: sourceId, id });
  }
  async function resolveFile(sha256: string) {
    const html = preview?.html?.[sha256];
    if (typeof html === "string") return `data:text/html;charset=utf-8,${encodeURIComponent(html)}`;
    return unsavedLink(sha256, preview?.view, async () => (await client.call("file-url", { params: { sha256 } })).url);
  }
  return (
    <Sheet
      visible
      title={`New from ${entryName(props.entry)}`}
      screen={tab}
      onBack={busy ? undefined : props.onBack}
      onClose={() => {
        if (!busy) props.onClose();
      }}
      footer={
        <>
          {/* The one place for what is wrong. It keeps its room, so nothing moves as somebody types. */}
          <View style={{ minHeight: tab === "form" ? 8 + 40 * fontScale : 0 }}>
            {error ? <Note tone="error">{error}</Note> : tab === "form" && input.error ? <Note>{input.error}</Note> : null}
          </View>
          <Button
            title="Create"
            kind="primary"
            disabled={!input.data || !title.trim()}
            busy={busy}
            onPress={() => void run(create, problem)}
          />
        </>
      }
    >
      <Segmented
        label="New page"
        options={[
          { value: "form", label: "Form" },
          { value: "page", label: "Page" },
        ]}
        value={tab}
        onChange={setTab}
        disabled={busy}
      />
      {tab === "form" ? (
        <View pointerEvents={busy ? "none" : "auto"} style={{ gap: 10 }}>
          <Note>
            {before ? S.templates.kept : S.templates.start} Only you can see it in {props.source}.
          </Note>
          {before ? (
            <Button
              size="small"
              title={S.templates.startEmpty}
              onPress={() => {
                setAnswers({});
                setTitle("");
                setBefore(false);
              }}
            />
          ) : null}
          {fields && !ownTitle ? (
            <Field
              label="Title"
              value={title}
              editable={!busy}
              onChangeText={(v) => {
                setTitle(v);
                setRetry(uploadRetryId());
              }}
            />
          ) : null}
          {fields ? (
            <PageInputs
              fields={fields}
              answers={answers}
              change={(a) => {
                setAnswers(a);
                setRetry(uploadRetryId());
              }}
              upload={(photo, done) =>
                void run(async () => {
                  const sharp = sharpChoice(client);
                  const [item] = photo ? await pickPhotos("library", sharp) : await readFiles((await pickFiles()).slice(0, 1), sharp);
                  if (item) {
                    const [file] = await uploadFiles(client, [item]);
                    if (!file) return;
                    keepChosen(file, item);
                    done(file);
                  }
                })
              }
            />
          ) : null}
        </View>
      ) : input.error ? (
        <Note>{input.error}</Note>
      ) : preview ? (
        <PostWebView
          serverUrl={serverUrl}
          posts={[{ id: "preview", title, attachments: [{ index: 0, template, data: preview.view }] }]}
          markers={{}}
          resolveFile={resolveFile}
          full={false}
          onFull={() => undefined}
        />
      ) : (
        <Note>{problem || "Loading…"}</Note>
      )}
    </Sheet>
  );
}
