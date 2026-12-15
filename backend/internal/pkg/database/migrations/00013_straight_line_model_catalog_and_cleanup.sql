-- +goose Up
-- Straight-line Model <-> Channel decouple (channel SupportedModels & ModelMapping are single source of truth)
-- and purge of legacy demo seed file rows.

DELETE FROM upload_files
WHERE id IN ('f_canvas_demo_01', 'f_media_demo_02', 'f_invoice_demo_03', 'f_release_demo_04');

ALTER TABLE model_catalog
    DROP COLUMN IF EXISTS provider_account_id,
    DROP COLUMN IF EXISTS upstream_model_id;

-- +goose Down
ALTER TABLE model_catalog
    ADD COLUMN IF NOT EXISTS provider_account_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS upstream_model_id   VARCHAR(128) NOT NULL DEFAULT '';
