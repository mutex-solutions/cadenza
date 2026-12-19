// Readers for CSV, TSV and other delimited chart data that never evaluate
// strings: d3-dsv's parse() builds each row with new Function, which a CSP
// without 'unsafe-eval' (the web app and the phone's WebView) refuses.
import { dsvFormat } from "d3-dsv";

interface DelimitedFormat {
  delimiter?: string;
  header?: string[];
}

type Reader = ((data: unknown, format?: DelimitedFormat) => Record<string, string>[]) & { responseType: string };

function rows(data: unknown, delimiter: string, header?: string[]): Record<string, string>[] {
  const all = dsvFormat(delimiter).parseRows(String(data));
  const names = header ?? all.shift() ?? [];
  return all.map((row) => {
    const o: Record<string, string> = {};
    names.forEach((name, i) => {
      o[name] = row[i] ?? "";
    });
    return o;
  });
}

function reader(fixed?: string): Reader {
  const read = (data: unknown, format: DelimitedFormat = {}) => rows(data, fixed ?? format.delimiter ?? ",", format.header);
  return Object.assign(read, { responseType: "text" });
}

/** vega format name → reader, to register with vega's formats(). */
export const delimitedReaders: Record<string, Reader> = { csv: reader(","), tsv: reader("\t"), dsv: reader() };
