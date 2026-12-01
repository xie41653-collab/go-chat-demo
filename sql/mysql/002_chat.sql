-- 在已有 base 数据库中执行，不包含任何预置账户或密码。
CREATE TABLE IF NOT EXISTS chat_user (
 id BIGINT NOT NULL AUTO_INCREMENT,
 username VARCHAR(32) NOT NULL,
 nickname VARCHAR(50) NOT NULL,
 password_hash VARCHAR(100) NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 create_by BIGINT NULL,
 create_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 update_by BIGINT NULL,
 update_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 is_deleted TINYINT NOT NULL DEFAULT 0,
 PRIMARY KEY (id),
 UNIQUE KEY uk_user_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS chat_conversation (
 id BIGINT NOT NULL AUTO_INCREMENT,
 kind VARCHAR(10) NOT NULL,
 name VARCHAR(100) NOT NULL DEFAULT '',
 owner_id BIGINT NOT NULL,
 direct_key VARCHAR(64) NULL,
 create_by BIGINT NULL,
 create_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 update_by BIGINT NULL,
 update_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 is_deleted TINYINT NOT NULL DEFAULT 0,
 PRIMARY KEY (id),
 UNIQUE KEY uk_conversation_direct (direct_key),
 CONSTRAINT fk_conversation_owner FOREIGN KEY (owner_id) REFERENCES chat_user(id),
 CONSTRAINT ck_conversation_kind CHECK (kind IN ('direct','group'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS chat_member (
 id BIGINT NOT NULL AUTO_INCREMENT,
 conversation_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 create_by BIGINT NULL,
 create_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 update_by BIGINT NULL,
 update_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 is_deleted TINYINT NOT NULL DEFAULT 0,
 PRIMARY KEY (id),
 UNIQUE KEY uk_member (conversation_id,user_id),
 KEY idx_member_user (user_id,is_deleted,conversation_id),
 CONSTRAINT fk_member_conversation FOREIGN KEY (conversation_id) REFERENCES chat_conversation(id),
 CONSTRAINT fk_member_user FOREIGN KEY (user_id) REFERENCES chat_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS chat_message (
 id BIGINT NOT NULL AUTO_INCREMENT,
 conversation_id BIGINT NOT NULL,
 sender_id BIGINT NOT NULL,
 client_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 content TEXT NOT NULL,
 create_by BIGINT NULL,
 create_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 update_by BIGINT NULL,
 update_time DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 is_deleted TINYINT NOT NULL DEFAULT 0,
 PRIMARY KEY (id),
 UNIQUE KEY uk_message_client (sender_id,client_id),
 KEY idx_message_cursor (conversation_id,is_deleted,id),
 CONSTRAINT fk_message_conversation FOREIGN KEY (conversation_id) REFERENCES chat_conversation(id),
 CONSTRAINT fk_message_sender FOREIGN KEY (sender_id) REFERENCES chat_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
