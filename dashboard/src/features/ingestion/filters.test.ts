import { describe, expect, it } from "vitest";

import {
  buildIngestionQueryString,
  ingestionApiFilters,
  parseIngestionSearchParams,
} from "./filters";

describe("ingestion filters", () => {
  it("memvalidasi status dan source_type dari query", () => {
    expect(
      parseIngestionSearchParams({
        status: "FAILED",
        source_type: "bank_statement",
        import: "imp-1",
      }),
    ).toEqual({
      status: "failed",
      source_type: "bank_statement",
      import_id: "imp-1",
    });
    expect(parseIngestionSearchParams({ status: "unknown", source_type: "other" })).toEqual({
      status: undefined,
      source_type: undefined,
      import_id: undefined,
    });
  });

  it("membangun query string dan filter API", () => {
    expect(buildIngestionQueryString({ status: "completed", import_id: "x" })).toBe(
      "status=completed&import=x",
    );
    expect(ingestionApiFilters({ status: "failed", source_type: "provider_report" })).toEqual({
      status: "failed",
      source_type: "provider_report",
    });
  });
});
