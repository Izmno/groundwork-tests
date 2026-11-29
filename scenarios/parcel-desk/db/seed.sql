-- Seed for Parcel Desk: 2,000,000 parcels delivered in October 2026.
-- Runs after parcel-api applied its migrations (the checks run it with
-- psql once the service is ready). Does nothing if the seed rows already exist.
\timing on
INSERT INTO parcels (code, sender, recipient, weight_g, postcode, status, created_at, delivered_at)
SELECT 'PD-' || upper(substr(h, 1, 4)) || '-' || upper(substr(h, 5, 4)),
       'Sender ' || (i % 5000),
       'Recipient ' || i,
       1 + (i::bigint * 7919) % 30000,
       (1000 + i % 9000)::text,
       'delivered',
       ts - interval '2 days',
       ts
FROM (
    SELECT i,
           lpad(to_hex(i), 8, '0') AS h,
           timestamptz '2026-10-01 00:00:00+00' + i * interval '1.3 seconds' AS ts
    FROM generate_series(1, 2000000) AS i
) s
WHERE NOT EXISTS (SELECT 1 FROM parcels WHERE code = 'PD-0000-0001');
ANALYZE parcels;
REFRESH MATERIALIZED VIEW daily_counts;
SELECT count(*) AS delivered_october FROM parcels
WHERE status = 'delivered' AND delivered_at >= '2026-10-01' AND delivered_at < '2026-11-01';
