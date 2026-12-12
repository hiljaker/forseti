DROP TABLE reserve_policies;
DROP TABLE fee_schedules;

ALTER TABLE provider_accounts
    DROP CONSTRAINT provider_accounts_organization_id_id_key;
