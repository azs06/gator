-- +goose Up
ALTER TABLE feeds
DROP CONSTRAINT feeds_user_id_fkey;

ALTER TABLE feeds
ADD CONSTRAINT feeds_user_id_fkey
FOREIGN KEY (user_id)
REFERENCES users(id)
ON DELETE CASCADE;

-- +goose Down
ALTER TABLE feeds
DROP CONSTRAINT feeds_user_id_fkey;

ALTER TABLE feeds
ADD CONSTRAINT feeds_user_id_fkey
FOREIGN KEY (user_id)
REFERENCES users(id);
