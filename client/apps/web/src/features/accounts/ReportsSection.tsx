import { ContentReports } from "./ContentReports.tsx";
import { Reports } from "./Reports.tsx";

/**
 * Admin → Content reports: takedown notices and abuse reports from the public
 * form (take down, restore, keep down), then reports on accounts.
 */
export function ReportsSection() {
  return (
    <>
      <ContentReports />
      <Reports />
    </>
  );
}
