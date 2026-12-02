-- +goose Up
UPDATE users SET role = 'admin', updated_at = now() WHERE role = 'super_admin';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN (
        'admin',
        'rector',
        'prorector',
        'rectorate_staff',
        'dean',
        'vice_dean',
        'teacher'
    ));

-- +goose Down
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN (
        'super_admin',
        'admin',
        'rector',
        'prorector',
        'rectorate_staff',
        'dean',
        'vice_dean',
        'teacher'
    ));
