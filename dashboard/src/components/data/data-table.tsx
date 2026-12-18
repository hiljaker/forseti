"use client";

import Box from "@mui/material/Box";
import Skeleton from "@mui/material/Skeleton";
import Table from "@mui/material/Table";
import TableBody from "@mui/material/TableBody";
import TableCell from "@mui/material/TableCell";
import TableContainer from "@mui/material/TableContainer";
import TableHead from "@mui/material/TableHead";
import TablePagination from "@mui/material/TablePagination";
import TableRow from "@mui/material/TableRow";
import TableSortLabel from "@mui/material/TableSortLabel";
import Typography from "@mui/material/Typography";
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type RowData,
  type SortingState,
} from "@tanstack/react-table";
import { useState, type ReactNode } from "react";

import { fontFamilies } from "@/theme/tokens";

export type DataTablePagination = {
  pageIndex: number;
  pageSize: number;
  totalCount: number;
  onPageChange: (pageIndex: number) => void;
  onPageSizeChange: (pageSize: number) => void;
};

export type DataTableProps<TData extends RowData> = {
  columns: ColumnDef<TData, unknown>[];
  data: TData[];
  getRowId?: (row: TData) => string;
  pagination?: DataTablePagination;
  dense?: boolean;
  ariaLabel?: string;
  emptyState?: ReactNode;
  minWidth?: number;
};

function alignmentSx(align: "left" | "center" | "right" | undefined) {
  if (align === "right") {
    return { textAlign: "right" } as const;
  }
  if (align === "center") {
    return { textAlign: "center" } as const;
  }
  return { textAlign: "left" } as const;
}

export function DataTable<TData extends RowData>({
  columns,
  data,
  getRowId,
  pagination,
  dense = false,
  ariaLabel,
  emptyState,
  minWidth = 720,
}: DataTableProps<TData>) {
  const [sorting, setSorting] = useState<SortingState>([]);

  // react-hooks/incompatible-library: TanStack Table owns its own table memoization.
  // eslint-disable-next-line react-hooks/incompatible-library
  const table = useReactTable<TData>({
    data,
    columns,
    ...(getRowId ? { getRowId: (row) => getRowId(row) } : {}),
    state: {
      sorting,
      ...(pagination
        ? { pagination: { pageIndex: pagination.pageIndex, pageSize: pagination.pageSize } }
        : {}),
    },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    ...(pagination
      ? {
          manualPagination: true,
          pageCount: Math.max(1, Math.ceil(pagination.totalCount / pagination.pageSize)),
        }
      : {}),
  });

  const rows = table.getRowModel().rows;
  const columnCount = Math.max(1, table.getAllLeafColumns().length);

  return (
    <Box>
      <TableContainer>
        <Table size={dense ? "small" : "medium"} aria-label={ariaLabel} sx={{ minWidth }}>
          <TableHead>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => {
                  const meta = header.column.columnDef.meta;
                  const sorted = header.column.getIsSorted();
                  const canSort = header.column.getCanSort();
                  return (
                    <TableCell
                      key={header.id}
                      sx={{
                        ...alignmentSx(meta?.align),
                        ...(meta?.width ? { width: meta.width } : {}),
                      }}
                      aria-sort={
                        sorted === "asc"
                          ? "ascending"
                          : sorted === "desc"
                            ? "descending"
                            : canSort
                              ? "none"
                              : undefined
                      }
                    >
                      {header.isPlaceholder ? null : canSort ? (
                        <TableSortLabel
                          active={sorted !== false}
                          direction={sorted === "asc" ? "asc" : "desc"}
                          onClick={header.column.getToggleSortingHandler()}
                        >
                          {flexRender(header.column.columnDef.header, header.getContext())}
                        </TableSortLabel>
                      ) : (
                        flexRender(header.column.columnDef.header, header.getContext())
                      )}
                    </TableCell>
                  );
                })}
              </TableRow>
            ))}
          </TableHead>
          <TableBody>
            {rows.length === 0 ? (
              <TableRow>
                <TableCell colSpan={columnCount} sx={{ py: 6, px: 2, textAlign: "center" }}>
                  {emptyState ?? (
                    <Typography variant="body2" color="text.secondary">
                      Belum ada data untuk ditampilkan.
                    </Typography>
                  )}
                </TableCell>
              </TableRow>
            ) : (
              rows.map((row) => (
                <TableRow key={row.id} hover>
                  {row.getVisibleCells().map((cell) => {
                    const meta = cell.column.columnDef.meta;
                    return (
                      <TableCell
                        key={cell.id}
                        sx={{
                          ...alignmentSx(meta?.align),
                          ...(meta?.mono
                            ? {
                                fontFamily: fontFamilies.mono,
                                fontSize: "0.76rem",
                                fontVariantNumeric: "tabular-nums",
                              }
                            : {}),
                        }}
                      >
                        {flexRender(cell.column.columnDef.cell, cell.getContext())}
                      </TableCell>
                    );
                  })}
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </TableContainer>
      {pagination ? (
        <TablePagination
          component="div"
          count={pagination.totalCount}
          page={pagination.pageIndex}
          rowsPerPage={pagination.pageSize}
          rowsPerPageOptions={[10, 25, 50, 100]}
          onPageChange={(_, nextPage) => pagination.onPageChange(nextPage)}
          onRowsPerPageChange={(event) => pagination.onPageSizeChange(Number(event.target.value))}
          labelRowsPerPage="Baris per halaman"
          labelDisplayedRows={({ from, to, count }) => `${from}-${to} dari ${count}`}
          sx={{ borderTop: "1px solid", borderColor: "divider", mt: 0 }}
        />
      ) : null}
    </Box>
  );
}

export function TableSkeleton({
  rows = 5,
  columns = 4,
}: {
  rows?: number;
  columns?: number;
}) {
  return (
    <TableContainer aria-busy="true" aria-label="Memuat tabel">
      <Table size="small" sx={{ minWidth: 720 }}>
        <TableHead>
          <TableRow>
            {Array.from({ length: columns }, (_, index) => (
              <TableCell key={index}>
                <Skeleton variant="text" width="60%" />
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {Array.from({ length: rows }, (_, rowIndex) => (
            <TableRow key={rowIndex}>
              {Array.from({ length: columns }, (_, columnIndex) => (
                <TableCell key={columnIndex}>
                  <Skeleton variant="text" width={columnIndex === 0 ? "80%" : "55%"} />
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
