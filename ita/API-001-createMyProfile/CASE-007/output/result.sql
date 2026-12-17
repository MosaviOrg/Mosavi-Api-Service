-- CASE-007: the user already exists, creation is rejected, the original record is not overwritten (name is still existing)
SELECT (name = 'existing') AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
