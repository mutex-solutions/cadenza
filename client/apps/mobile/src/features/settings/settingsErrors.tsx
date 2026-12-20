/**
 * One error line per source in Settings, so each different load error shows once instead of every section repeating
 * "Can't reach the server".
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { Note } from "../../ui/Note";

type Report = (key: string, message: string) => void;

const ErrorsContext = createContext<Report | null>(null);

export function SettingsErrors(props: { children: ReactNode }) {
  const [errors, setErrors] = useState<Record<string, string>>({});
  const report = useCallback<Report>((key, message) => {
    setErrors((e) => (e[key] === message ? e : { ...e, [key]: message }));
  }, []);
  const unique = useMemo(() => [...new Set(Object.values(errors).filter(Boolean))], [errors]);
  return (
    <ErrorsContext.Provider value={report}>
      {unique.map((m) => (
        <Note key={m} tone="error" testID="settings-error">
          {m}
        </Note>
      ))}
      {props.children}
    </ErrorsContext.Provider>
  );
}

/**
 * Reports this section's load error ("" when it loaded) to the source's error line; returns the message to show in the
 * section itself when no Settings screen collects it.
 */
export function useLoadError(key: string, message: string): string {
  const report = useContext(ErrorsContext);
  useEffect(() => report?.(key, message), [report, key, message]);
  return report ? "" : message;
}
