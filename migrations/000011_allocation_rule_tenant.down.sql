ALTER TABLE allocations
    DROP CONSTRAINT allocations_rule_fkey;

ALTER TABLE allocations
    ADD CONSTRAINT allocations_rule_id_fkey
    FOREIGN KEY (rule_id)
    REFERENCES matching_rules (id);

ALTER TABLE matching_rules
    DROP CONSTRAINT matching_rules_organization_id_id_key;
