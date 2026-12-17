import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "@mui/material/styles";
import type { ColumnDef } from "@tanstack/react-table";
import { describe, expect, it, vi } from "vitest";

import { theme } from "@/theme/theme";

import { DataTable } from "./data-table";

type Row = {
  id: string;
  reference: string;
  amountMinor: number;
};

const columns: ColumnDef<Row, unknown>[] = [
  { accessorKey: "reference", header: "Referensi" },
  {
    accessorKey: "amountMinor",
    header: "Nominal",
    meta: { align: "right", mono: true },
  },
];

const rows: Row[] = [
  { id: "1", reference: "ORD-1001", amountMinor: 1_000_000 },
  { id: "2", reference: "ORD-1002", amountMinor: 500_000 },
];

describe("DataTable", () => {
  it("merender baris dan memanggil callback pagination server-side", async () => {
    const user = userEvent.setup();
    const onPageChange = vi.fn();
    const onPageSizeChange = vi.fn();
    render(
      <ThemeProvider theme={theme}>
        <DataTable
          columns={columns}
          data={rows}
          getRowId={(row) => row.id}
          pagination={{
            pageIndex: 0,
            pageSize: 10,
            totalCount: 25,
            onPageChange,
            onPageSizeChange,
          }}
          ariaLabel="Tabel uji"
        />
      </ThemeProvider>,
    );

    expect(screen.getByText("ORD-1001")).toBeInTheDocument();
    expect(screen.getByText("ORD-1002")).toBeInTheDocument();
    expect(screen.getByText("1-10 dari 25")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /next page/i }));
    expect(onPageChange).toHaveBeenCalledWith(1);
  });

  it("menampilkan empty state saat data kosong", () => {
    render(
      <ThemeProvider theme={theme}>
        <DataTable columns={columns} data={[]} emptyState={<span>Tidak ada exception</span>} />
      </ThemeProvider>,
    );
    expect(screen.getByText("Tidak ada exception")).toBeInTheDocument();
  });
});
