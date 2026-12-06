CREATE TABLE IF NOT EXISTS t_channel_callback (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    provider_code VARCHAR(64) NOT NULL,
    callback_id VARCHAR(128) NOT NULL,
    received_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    content_type VARCHAR(128) NULL,
    headers JSON NULL,
    body MEDIUMBLOB NOT NULL,
    verification_status TINYINT NOT NULL DEFAULT 0 COMMENT '0 pending, 1 verified, 2 rejected',
    process_status TINYINT NOT NULL DEFAULT 0 COMMENT '0 pending, 1 emitted, 2 failed',
    last_error VARCHAR(1024) NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_provider_callback (provider_code, callback_id),
    KEY idx_callback_process (process_status, received_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS t_event_outbox (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    event_id VARCHAR(64) NOT NULL,
    topic VARCHAR(160) NOT NULL,
    event_type VARCHAR(160) NOT NULL,
    aggregate_type VARCHAR(80) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    aggregate_version BIGINT NOT NULL DEFAULT 0,
    payload JSON NOT NULL,
    status TINYINT NOT NULL DEFAULT 0,
    attempts INT NOT NULL DEFAULT 0,
    next_retry_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    lease_owner VARCHAR(128) NULL,
    lease_until DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    published_at DATETIME(3) NULL,
    last_error VARCHAR(1024) NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_event_id (event_id),
    KEY idx_outbox_dispatch (status, next_retry_at, lease_until, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
