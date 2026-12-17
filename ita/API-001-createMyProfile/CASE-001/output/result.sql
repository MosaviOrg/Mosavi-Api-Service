-- CASE-001: normal creation, fields mapped correctly
SELECT (name = 'nickname' AND avatar = 'http://x/a.png' AND about = 'bio' AND created_at = 1000) AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
