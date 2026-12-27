-- Deterministic UI E2E fixture untuk organisasi nus pada database fresh.
-- ID dipilih tetap agar test dapat merujuk halaman detail tanpa query tambahan.

INSERT INTO provider_accounts (
  id, organization_id, provider_code, name, external_account_ref, config, status
)
SELECT
  '11111111-1111-4111-8111-111111111101',
  o.id,
  'beta',
  'Beta E2E',
  'BETA-E2E',
  '{}'::jsonb,
  'active'
FROM organizations o
WHERE o.slug = 'nus';

INSERT INTO bank_accounts (
  id, organization_id, bank_name, account_number_masked, currency, status
)
SELECT
  '11111111-1111-4111-8111-111111111102',
  o.id,
  'Bank E2E',
  '****5678',
  'IDR',
  'active'
FROM organizations o
WHERE o.slug = 'nus';

INSERT INTO expected_payments (
  id, organization_id, provider_account_id, merchant_order_ref,
  expected_amount_minor, currency, status, reconciliation_status,
  amount_allocated_minor, amount_unallocated_minor, due_at, version
)
SELECT
  '11111111-1111-4111-8111-111111111103',
  o.id,
  '11111111-1111-4111-8111-111111111101',
  'ORD-E2E-1001',
  1000000,
  'IDR',
  'open',
  'unmatched',
  0,
  1000000,
  now(),
  1
FROM organizations o
WHERE o.slug = 'nus';

INSERT INTO periods (
  id, organization_id, start_date, end_date, timezone, status, version
)
SELECT
  '11111111-1111-4111-8111-111111111105',
  o.id,
  d.day,
  d.day,
  'GMT+7',
  'open',
  1
FROM organizations o
CROSS JOIN (SELECT (now() AT TIME ZONE 'Asia/Jakarta')::date AS day) d
WHERE o.slug = 'nus';

INSERT INTO exception_cases (
  id, organization_id, layer, type, reason_code, severity, status,
  entity_type, entity_id, amount_minor, currency, evidence, opened_at, due_at
)
SELECT
  '11111111-1111-4111-8111-111111111104',
  o.id,
  'payment',
  'missing_provider_record',
  'MISSING_PROVIDER_RECORD',
  'high',
  'open',
  'expected_payment',
  '11111111-1111-4111-8111-111111111103',
  1000000,
  'IDR',
  '{"merchant_order_ref":"ORD-E2E-1001"}'::jsonb,
  now(),
  now() + interval '2 days'
FROM organizations o
WHERE o.slug = 'nus';

INSERT INTO exception_cases (
  id, organization_id, layer, type, reason_code, severity, status,
  entity_type, entity_id, amount_minor, currency, evidence, opened_at, due_at
)
SELECT
  '11111111-1111-4111-8111-111111111106',
  o.id,
  'bank',
  'bank_fee',
  'BANK_FEE',
  'low',
  'open',
  'bank_account',
  '11111111-1111-4111-8111-111111111102',
  500000,
  'IDR',
  '{"note":"fixture keyboard"}'::jsonb,
  now(),
  now() + interval '3 days'
FROM organizations o
WHERE o.slug = 'nus';

-- Sesi deterministik untuk test non-login agar tidak memicu rate limit login.
INSERT INTO sessions (id, organization_id, user_id, token_hash, expires_at)
SELECT
  '11111111-1111-4111-8111-111111111201',
  o.id,
  u.id,
  'ee3ac0318aecf27eb74306e2f37bd6a1f904d1fa9048933aa8bd9f862e6a147f',
  now() + interval '1 day'
FROM organizations o
JOIN users u ON u.organization_id = o.id
WHERE o.slug = 'nus' AND u.email = 'analyst@example.test';

INSERT INTO sessions (id, organization_id, user_id, token_hash, expires_at)
SELECT
  '11111111-1111-4111-8111-111111111202',
  o.id,
  u.id,
  '585213d6eb56374ad15749de0be85368bc702879aec77dfc5e1e10b37852a25b',
  now() + interval '1 day'
FROM organizations o
JOIN users u ON u.organization_id = o.id
WHERE o.slug = 'nus' AND u.email = 'supervisor@example.test';

INSERT INTO sessions (id, organization_id, user_id, token_hash, expires_at)
SELECT
  '11111111-1111-4111-8111-111111111203',
  o.id,
  u.id,
  '4ef601c3702c8e38d29008b4c80bdc8492f18e30939d3f06ca9fa2668cf20495',
  now() + interval '1 day'
FROM organizations o
JOIN users u ON u.organization_id = o.id
WHERE o.slug = 'nus' AND u.email = 'admin@example.test';

-- Pengguna fixture dianggap sudah menyelesaikan onboarding agar test lain
-- tidak tertutup tour. Spec onboarding mendaftarkan user baru sendiri.
UPDATE users
SET onboarding_completed_at = now(),
    onboarding_version = 1;
