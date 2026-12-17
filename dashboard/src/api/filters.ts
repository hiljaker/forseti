export type ReportFilters = {
  period_id?: string | undefined;
  provider_account_id?: string | undefined;
  layer?: string | undefined;
  bank_account_id?: string | undefined;
};

export type ExceptionListFilters = {
  layer?: string | undefined;
  type?: string | undefined;
  severity?: string | undefined;
  status?: string | undefined;
  assignee_id?: string | undefined;
  limit?: number | undefined;
  cursor?: string | undefined;
};

export type RunListFilters = {
  provider_account_id?: string | undefined;
  status?: string | undefined;
  limit?: number | undefined;
};

export type ImportListFilters = {
  status?: string | undefined;
  source_type?: string | undefined;
};

export type ApprovalListFilters = {
  entity_type?: string | undefined;
  status?: string | undefined;
  limit?: number | undefined;
};
