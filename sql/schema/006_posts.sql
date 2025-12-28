-- +goose Up
CREATE TABLE posts(
id UUID PRIMARY KEY NOT NULL,
created_at TIMESTAMP,
updated_at TIMESTAMP,
title TEXT NOT NULL,
url TEXT NOT NULL UNIQUE,
description TEXT,
published_at TIMESTAMP,
feed_id UUID NOT NULL,
 CONSTRAINT feed_id FOREIGN KEY(feed_id) REFERENCES feeds(id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE posts;
