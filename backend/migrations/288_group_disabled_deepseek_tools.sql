-- Existing groups keep all five standalone endpoints. A price of zero still means free.
SET LOCAL lock_timeout = '5s';

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS disabled_deepseek_tools JSONB NOT NULL DEFAULT '[]'::jsonb;

COMMENT ON COLUMN groups.disabled_deepseek_tools IS '停用的 DeepSeek 独立工具标识列表，空数组表示全部启用';
