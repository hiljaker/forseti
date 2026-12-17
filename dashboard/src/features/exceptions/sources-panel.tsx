import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import type { ReactNode } from "react";

import type { ExceptionDetail } from "@/api/client";
import { formatDate, formatDateTime } from "@/lib/format/date";
import { formatMinor } from "@/lib/format/money";
import { fontFamilies } from "@/theme/tokens";

function SourceField({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: ReactNode;
  mono?: boolean;
}) {
  return (
    <Box
      sx={{
        display: "grid",
        gridTemplateColumns: "104px minmax(0, 1fr)",
        gap: 1,
        py: 0.75,
        borderBottom: "1px solid",
        borderColor: "divider",
        alignItems: "baseline",
        "&:last-of-type": { borderBottom: 0 },
      }}
    >
      <Typography variant="caption" color="text.secondary">
        {label}
      </Typography>
      <Typography
        component="div"
        sx={{
          fontSize: "0.78rem",
          wordBreak: "break-word",
          ...(mono ? { fontFamily: fontFamilies.mono, fontSize: "0.72rem" } : {}),
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

function SubSection({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <Box sx={{ mt: 2 }}>
      <Typography
        sx={{
          fontSize: "0.68rem",
          fontWeight: 600,
          letterSpacing: "0.03em",
          textTransform: "uppercase",
          color: "text.secondary",
          mb: 0.5,
        }}
      >
        {title}
      </Typography>
      {children}
    </Box>
  );
}

function EmptySource({ label }: { label: string }) {
  return (
    <Typography variant="body2" color="text.secondary" sx={{ mt: 1.5 }}>
      Tidak ada data {label} untuk exception ini.
    </Typography>
  );
}

function ListItem({
  title,
  subtitle,
  trailing,
}: {
  title: ReactNode;
  subtitle?: ReactNode;
  trailing?: ReactNode;
}) {
  return (
    <Box
      sx={{
        display: "flex",
        alignItems: "flex-start",
        justifyContent: "space-between",
        gap: 1.5,
        py: 1,
        borderBottom: "1px solid",
        borderColor: "divider",
        "&:last-of-type": { borderBottom: 0 },
      }}
    >
      <Box sx={{ minWidth: 0 }}>
        <Typography sx={{ fontSize: "0.76rem", fontWeight: 600, wordBreak: "break-word" }}>
          {title}
        </Typography>
        {subtitle ? (
          <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.25 }}>
            {subtitle}
          </Typography>
        ) : null}
      </Box>
      {trailing ? <Box sx={{ flexShrink: 0, textAlign: "right" }}>{trailing}</Box> : null}
    </Box>
  );
}

function MerchantSource({ merchant }: { merchant: ExceptionDetail["merchant"] }) {
  const expectedPayment = merchant.expected_payment;
  const attempts = merchant.payment_attempts;
  const financialEntry = merchant.financial_entry;
  const hasData = Boolean(expectedPayment) || attempts.length > 0 || Boolean(financialEntry);

  if (!hasData) {
    return <EmptySource label="merchant" />;
  }

  return (
    <>
      {expectedPayment ? (
        <SubSection title="Expected payment">
          <SourceField label="Order ref" value={expectedPayment.merchant_order_ref ?? "-"} mono />
          <SourceField
            label="Invoice ref"
            value={expectedPayment.merchant_invoice_ref ?? "-"}
            mono
          />
          <SourceField
            label="Expected ref"
            value={expectedPayment.merchant_expected_ref ?? "-"}
            mono
          />
          <SourceField
            label="Nominal"
            value={formatMinor(expectedPayment.expected_amount_minor, expectedPayment.currency)}
          />
          <SourceField
            label="Status"
            value={`${expectedPayment.status} · ${expectedPayment.reconciliation_status}`}
          />
          <SourceField
            label="Alokasi"
            value={`${formatMinor(expectedPayment.amount_allocated_minor, expectedPayment.currency)} / sisa ${formatMinor(expectedPayment.amount_unallocated_minor, expectedPayment.currency)}`}
          />
          <SourceField label="Jatuh tempo" value={formatDateTime(expectedPayment.due_at)} />
        </SubSection>
      ) : null}

      {financialEntry ? (
        <SubSection title="Financial entry">
          <SourceField label="Tipe" value={financialEntry.entry_type} />
          <SourceField
            label="Nominal"
            value={`${financialEntry.direction === "in" ? "+" : "-"}${formatMinor(financialEntry.amount_minor, financialEntry.currency)}`}
          />
          <SourceField label="Tanggal efektif" value={formatDate(financialEntry.effective_date)} />
          <SourceField label="Status" value={financialEntry.status} />
          <SourceField label="Source key" value={financialEntry.source_key} mono />
        </SubSection>
      ) : null}

      {attempts.length > 0 ? (
        <SubSection title={`Payment attempt (${attempts.length})`}>
          {attempts.slice(0, 8).map((attempt) => (
            <ListItem
              key={attempt.id}
              title={attempt.attempt_ref}
              subtitle={`${attempt.payment_method} · ${attempt.status} · ${formatDateTime(attempt.created_at)}`}
              trailing={formatMinor(attempt.requested_amount_minor, attempt.currency)}
            />
          ))}
        </SubSection>
      ) : null}
    </>
  );
}

function ProviderSource({ provider }: { provider: ExceptionDetail["provider"] }) {
  const account = provider.provider_account;
  const transactions = provider.provider_transactions;
  const batch = provider.settlement_batch;
  const payout = provider.payout;
  const hasData = Boolean(account) || transactions.length > 0 || Boolean(batch) || Boolean(payout);

  if (!hasData) {
    return <EmptySource label="provider" />;
  }

  return (
    <>
      {account ? (
        <SubSection title="Provider account">
          <SourceField label="Nama" value={account.name} />
          <SourceField label="Kode" value={account.provider_code} mono />
          <SourceField label="External ref" value={account.external_account_ref} mono />
          <SourceField label="Status" value={account.status} />
        </SubSection>
      ) : null}

      {transactions.length > 0 ? (
        <SubSection title={`Transaksi provider (${transactions.length})`}>
          {transactions.slice(0, 8).map((transaction) => (
            <ListItem
              key={transaction.id}
              title={transaction.provider_transaction_id}
              subtitle={`${transaction.type} · ${transaction.status_raw} · recon ${transaction.reconciliation_status}`}
              trailing={formatMinor(transaction.amount_minor, transaction.currency)}
            />
          ))}
        </SubSection>
      ) : null}

      {batch ? (
        <SubSection title="Settlement batch">
          <SourceField label="Batch ref" value={batch.batch_ref ?? "-"} mono />
          <SourceField
            label="Periode"
            value={`${formatDate(batch.period_start)} - ${formatDate(batch.period_end)}`}
          />
          <SourceField label="Gross" value={formatMinor(batch.gross_minor, batch.currency)} />
          <SourceField label="Fee" value={formatMinor(batch.fee_minor, batch.currency)} />
          <SourceField label="Tax" value={formatMinor(batch.tax_minor, batch.currency)} />
          <SourceField label="Net" value={formatMinor(batch.net_minor, batch.currency)} />
          <SourceField
            label="Carry forward"
            value={formatMinor(batch.carry_forward_minor, batch.currency)}
          />
          <SourceField label="Status" value={batch.status} />
        </SubSection>
      ) : null}

      {payout ? (
        <SubSection title="Payout">
          <SourceField label="Payout ref" value={payout.payout_ref} mono />
          <SourceField
            label="Nominal"
            value={formatMinor(payout.amount_minor, payout.currency)}
          />
          <SourceField label="Status" value={`${payout.status} · ${payout.allocation_status}`} />
          <SourceField
            label="Alokasi"
            value={`${formatMinor(payout.allocated_amount_minor, payout.currency)} / sisa ${formatMinor(payout.unallocated_amount_minor, payout.currency)}`}
          />
        </SubSection>
      ) : null}
    </>
  );
}

function BankSource({ bank }: { bank: ExceptionDetail["bank"] }) {
  const account = bank.bank_account;
  const statement = bank.bank_statement;
  const statementEntries = bank.bank_statement_entries;
  const bankEntries = bank.bank_entries;
  const hasData =
    Boolean(account) ||
    Boolean(statement) ||
    statementEntries.length > 0 ||
    bankEntries.length > 0;

  if (!hasData) {
    return <EmptySource label="bank" />;
  }

  return (
    <>
      {account ? (
        <SubSection title="Bank account">
          <SourceField label="Bank" value={account.bank_name} />
          <SourceField label="Rekening" value={account.account_number_masked} mono />
          <SourceField label="Currency" value={account.currency} />
          <SourceField label="Status" value={account.status} />
        </SubSection>
      ) : null}

      {statement ? (
        <SubSection title="Bank statement">
          <SourceField label="Statement ref" value={statement.statement_ref} mono />
          <SourceField
            label="Periode"
            value={`${formatDate(statement.period_start)} - ${formatDate(statement.period_end)}`}
          />
          <SourceField label="Status" value={statement.status} />
          <SourceField label="Imported" value={formatDateTime(statement.imported_at)} />
        </SubSection>
      ) : null}

      {statementEntries.length > 0 ? (
        <SubSection title={`Statement entry (${statementEntries.length})`}>
          {statementEntries.slice(0, 8).map((entry) => (
            <ListItem
              key={entry.id}
              title={`Baris ${entry.row_number} · ${entry.direction}`}
              subtitle={`${formatDate(entry.effective_date)} · ${entry.reference || entry.description || "-"} · ${entry.status}`}
              trailing={formatMinor(entry.amount_minor, entry.currency)}
            />
          ))}
        </SubSection>
      ) : null}

      {bankEntries.length > 0 ? (
        <SubSection title={`Bank entry (${bankEntries.length})`}>
          {bankEntries.slice(0, 8).map((entry) => (
            <ListItem
              key={entry.id}
              title={entry.entry_type}
              subtitle={`${formatDate(entry.effective_date)} · ${entry.reference || "-"} · ${entry.status}`}
              trailing={formatMinor(entry.amount_minor, entry.currency)}
            />
          ))}
        </SubSection>
      ) : null}
    </>
  );
}

export function ExceptionSourcesPanel({ detail }: { detail: ExceptionDetail }) {
  return (
    <Paper
      component="section"
      aria-label="Tiga sumber data"
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "1fr", lg: "repeat(3, minmax(0, 1fr))" },
        gap: "1px",
        backgroundColor: "divider",
        overflow: "hidden",
      }}
    >
      <Box sx={{ backgroundColor: "background.paper", p: 2.25, minWidth: 0 }}>
        <Typography variant="h3" component="h2">
          Merchant
        </Typography>
        <Typography variant="caption" color="text.secondary">
          Catatan internal dan pembayaran
        </Typography>
        <MerchantSource merchant={detail.merchant} />
      </Box>
      <Box sx={{ backgroundColor: "background.paper", p: 2.25, minWidth: 0 }}>
        <Typography variant="h3" component="h2">
          Provider
        </Typography>
        <Typography variant="caption" color="text.secondary">
          Transaksi, batch, dan payout
        </Typography>
        <ProviderSource provider={detail.provider} />
      </Box>
      <Box sx={{ backgroundColor: "background.paper", p: 2.25, minWidth: 0 }}>
        <Typography variant="h3" component="h2">
          Bank
        </Typography>
        <Typography variant="caption" color="text.secondary">
          Mutasi dan ledger bank
        </Typography>
        <BankSource bank={detail.bank} />
      </Box>
    </Paper>
  );
}
