-- Phase 2 初始迁移：最小占位表 health，用于验证 golang-migrate 流程。
-- Phase 3 新增 users 表之前先 up 这个。
CREATE TABLE IF NOT EXISTS health (
    id         INT          NOT NULL AUTO_INCREMENT,
    service    VARCHAR(128) NOT NULL,
    status     VARCHAR(32)  NOT NULL DEFAULT 'ok',
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uk_service (service)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
