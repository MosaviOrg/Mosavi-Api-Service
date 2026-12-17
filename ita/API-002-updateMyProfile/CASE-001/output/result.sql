-- CASE-001: name/avatar updated, about (not sent) stays unchanged
SELECT (name = 'new-name' AND avatar = 'http://x/a.png' AND about = 'keep-about') AS ok
FROM user_profile
WHERE pubkey = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
