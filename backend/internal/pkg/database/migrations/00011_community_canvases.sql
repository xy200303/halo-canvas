-- +goose Up
-- Community shared canvases (lightweight sanitized topology JSON + cover URL, likes, comments, and remix counter)

CREATE TABLE IF NOT EXISTS community_canvases (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    share_code        VARCHAR(24) NOT NULL UNIQUE,
    source_project_id VARCHAR(128) NOT NULL DEFAULT '',
    author_phone      VARCHAR(32) NOT NULL,
    author_name       VARCHAR(64) NOT NULL DEFAULT '',
    is_official       BOOLEAN NOT NULL DEFAULT FALSE,
    title             VARCHAR(128) NOT NULL,
    summary           TEXT NOT NULL DEFAULT '',
    category          VARCHAR(32) NOT NULL DEFAULT '电商广告',
    aspect_ratio      VARCHAR(16) NOT NULL DEFAULT '9:16',
    cover_url         TEXT NOT NULL DEFAULT '',
    node_count        INTEGER NOT NULL DEFAULT 0 CHECK (node_count >= 0),
    connection_count  INTEGER NOT NULL DEFAULT 0 CHECK (connection_count >= 0),
    models_used       JSONB NOT NULL DEFAULT '[]'::jsonb,
    canvas_snapshot   JSONB NOT NULL DEFAULT '{}'::jsonb,
    visibility        VARCHAR(16) NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'unlisted')),
    status            VARCHAR(16) NOT NULL DEFAULT 'published' CHECK (status IN ('published', 'hidden')),
    is_featured       BOOLEAN NOT NULL DEFAULT FALSE,
    like_count        INTEGER NOT NULL DEFAULT 0 CHECK (like_count >= 0),
    comment_count     INTEGER NOT NULL DEFAULT 0 CHECK (comment_count >= 0),
    remix_count       INTEGER NOT NULL DEFAULT 0 CHECK (remix_count >= 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_community_canvases_feed
    ON community_canvases (visibility, status, is_featured DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_community_canvases_author
    ON community_canvases (author_phone, updated_at DESC);

CREATE TABLE IF NOT EXISTS community_canvas_likes (
    canvas_id   UUID NOT NULL REFERENCES community_canvases(id) ON DELETE CASCADE,
    user_phone  VARCHAR(32) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (canvas_id, user_phone)
);

CREATE TABLE IF NOT EXISTS community_canvas_comments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canvas_id    UUID NOT NULL REFERENCES community_canvases(id) ON DELETE CASCADE,
    author_phone VARCHAR(32) NOT NULL,
    author_name  VARCHAR(64) NOT NULL DEFAULT '',
    content      TEXT NOT NULL,
    parent_id    UUID NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_community_canvas_comments_canvas
    ON community_canvas_comments (canvas_id, created_at ASC);

INSERT INTO sys_role_perms (role_code, perm_code)
SELECT 'admin', 'menu.content.community'
WHERE EXISTS (SELECT 1 FROM sys_roles WHERE code = 'admin')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM sys_role_perms WHERE perm_code = 'menu.content.community';
DROP INDEX IF EXISTS idx_community_canvas_comments_canvas;
DROP TABLE IF EXISTS community_canvas_comments;
DROP TABLE IF EXISTS community_canvas_likes;
DROP INDEX IF EXISTS idx_community_canvases_author;
DROP INDEX IF EXISTS idx_community_canvases_feed;
DROP TABLE IF EXISTS community_canvases;
