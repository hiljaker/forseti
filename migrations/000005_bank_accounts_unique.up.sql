ALTER TABLE bank_accounts
    ADD CONSTRAINT bank_accounts_org_bank_number_key
    UNIQUE (organization_id, bank_name, account_number_masked);
