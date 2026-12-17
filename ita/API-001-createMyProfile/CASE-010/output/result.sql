-- CASE-010: relay partially succeeds (>=1 success counts as success), the DB has been written
SELECT (name = 'nickname') AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
