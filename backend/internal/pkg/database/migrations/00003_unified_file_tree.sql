-- +goose Up

-- 统一文件树扩展（对标《物业智能体》统一文件层铁律：只落库 file_id 与纯 ASCII object_key，绝不落库完整 URL）
ALTER TABLE upload_files
    ADD COLUMN IF NOT EXISTS scene VARCHAR(32) NOT NULL DEFAULT 'temp30d'
        CHECK (scene IN ('canvas_json', 'temp30d', 'avatar', 'invoice', 'release'));

ALTER TABLE upload_files
    ADD COLUMN IF NOT EXISTS folder_path VARCHAR(255) NOT NULL DEFAULT '/';

CREATE INDEX IF NOT EXISTS idx_upload_files_scene_folder
    ON upload_files(scene, folder_path, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_upload_files_scene_folder;
ALTER TABLE upload_files DROP COLUMN IF EXISTS folder_path;
ALTER TABLE upload_files DROP COLUMN IF EXISTS scene;
