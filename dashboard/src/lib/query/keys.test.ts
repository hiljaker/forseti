import { describe, expect, it } from "vitest";

import { queryKeys } from "./keys";

describe("queryKeys", () => {
  it("menormalkan urutan key dan mengabaikan filter kosong", () => {
    expect(queryKeys.exceptions.list({ status: "open", layer: undefined, severity: "" })).toEqual([
      "exceptions",
      "list",
      { status: "open" },
    ]);
    expect(queryKeys.exceptions.list({ layer: "payment", status: "open" })).toEqual(
      queryKeys.exceptions.list({ status: "open", layer: "payment" }),
    );
    expect(queryKeys.exceptions.detail("abc")).toEqual(["exceptions", "detail", "abc"]);
    expect(queryKeys.reports.summary({ period_id: "p-1" })).toEqual([
      "reports",
      "summary",
      { period_id: "p-1" },
    ]);
  });
});
