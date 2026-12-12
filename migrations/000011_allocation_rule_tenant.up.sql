ALTER TABLE matching_rules
    ADD CONSTRAINT matching_rules_organization_id_id_key UNIQUE (organization_id, id);

ALTER TABLE allocations
    DROP CONSTRAINT allocations_rule_id_fkey;

ALTER TABLE allocations
    ADD CONSTRAINT allocations_rule_fkey
    FOREIGN KEY (organization_id, rule_id)
    REFERENCES matching_rules (organization_id, id);
