DROP TABLE IF EXISTS reserve_movements;

ALTER TABLE reserve_policies
    DROP CONSTRAINT IF EXISTS reserve_policies_organization_id_id_key;
