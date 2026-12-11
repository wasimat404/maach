-- name: UpsertUserByPhone :one
-- Signs a phone number in, creating the user on first login. An existing customer
-- who signs in through the vendor app becomes a vendor; no other role changes here.
INSERT INTO users (phone, phone_verified_at, role, last_login_at)
VALUES (@phone, now(), @role, now())
ON CONFLICT (phone) DO UPDATE
   SET last_login_at     = now(),
       phone_verified_at = coalesce(users.phone_verified_at, now()),
       role              = CASE
                               WHEN users.role = 'customer' AND excluded.role = 'vendor' THEN 'vendor'
                               ELSE users.role
                           END
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = @id;

-- name: GrantAdmin :one
-- Bootstraps an administrator: creates the user or promotes an existing one.
INSERT INTO users (phone, role)
VALUES (@phone, 'admin')
ON CONFLICT (phone) DO UPDATE SET role = 'admin'
RETURNING id;
