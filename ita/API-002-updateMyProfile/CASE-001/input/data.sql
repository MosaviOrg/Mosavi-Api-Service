-- CASE-001 precondition: pkA already has a profile (name=old-name, about=keep-about)
INSERT INTO user_profile (pubkey, name, about, created_at, parse_ok, inserted_at)
VALUES ('79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798', 'old-name', 'keep-about', 1000, true, 1000);
