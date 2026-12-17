-- CASE-007 precondition: pkA already has a profile record (creation should return BE-002)
INSERT INTO user_profile (pubkey, name, created_at, parse_ok, inserted_at)
VALUES ('79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798', 'existing', 500, true, 500);
