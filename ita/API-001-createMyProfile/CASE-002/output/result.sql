-- CASE-002: created with name only, the other fields are empty defaults (not sent -> not in the INSERT)
SELECT (name = 'nickname' AND avatar IS NULL AND about IS NULL) AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
