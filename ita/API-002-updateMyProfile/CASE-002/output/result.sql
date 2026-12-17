-- CASE-002: no record -> upsert inserts a new row
SELECT (name = 'alice') AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
