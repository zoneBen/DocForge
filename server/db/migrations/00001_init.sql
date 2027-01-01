-- +goose Up
-- DocForge initial schema (docs/DocForge-单据与合同软件设计.md §8.2).
-- Forward-only migration. Rollback is a compensating script (DROP TABLE ...).

CREATE TABLE sys_user (
  id            BIGINT       NOT NULL AUTO_INCREMENT,
  username      VARCHAR(64)  NOT NULL,
  display_name  VARCHAR(128) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  role          VARCHAR(16)  NOT NULL DEFAULT 'CLERK', -- ADMIN / CLERK / VIEWER
  enabled       TINYINT(1)   NOT NULL DEFAULT 1,
  must_change_password TINYINT(1) NOT NULL DEFAULT 0,
  last_login_at DATETIME(3)  NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_user_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_refresh_token (
  id          BIGINT      NOT NULL AUTO_INCREMENT,
  user_id     BIGINT      NOT NULL,
  token_hash  CHAR(64)    NOT NULL,
  device_id   VARCHAR(128) NOT NULL DEFAULT '',
  device_name VARCHAR(128) NOT NULL DEFAULT '',
  ip          VARCHAR(64) NOT NULL DEFAULT '',
  expires_at  DATETIME(3) NOT NULL,
  revoked_at  DATETIME(3) NULL,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_refresh_hash (token_hash),
  KEY idx_refresh_user (user_id, expires_at),
  CONSTRAINT fk_refresh_user FOREIGN KEY (user_id) REFERENCES sys_user(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_company (
  id                TINYINT      NOT NULL DEFAULT 1,
  name              VARCHAR(128) NOT NULL,
  short_name        VARCHAR(64)  NULL,
  address           VARCHAR(255) NULL,
  phone             VARCHAR(64)  NULL,
  email             VARCHAR(128) NULL,
  tax_no            VARCHAR(64)  NULL,
  bank_name         VARCHAR(128) NULL,
  bank_account      VARCHAR(64)  NULL,
  logo_file_id      BIGINT       NULL,
  seal_file_id      BIGINT       NULL,
  signature_file_id BIGINT       NULL,
  updated_at        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_file (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  kind         VARCHAR(16)  NOT NULL, -- LOGO / SEAL / SIGNATURE / ASSET / RENDER / PDF_ARCHIVE / BACKUP
  file_name    VARCHAR(255) NOT NULL,
  mime         VARCHAR(128) NOT NULL,
  size_bytes   BIGINT       NOT NULL,
  sha256       CHAR(64)     NOT NULL,
  storage_path VARCHAR(500) NOT NULL,
  created_by   BIGINT       NULL,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_file_kind (kind),
  KEY idx_file_sha (kind, sha256)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_audit_log (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  user_id      BIGINT       NULL,
  username     VARCHAR(64)  NULL,
  action       VARCHAR(32)  NOT NULL,
  resource     VARCHAR(64)  NOT NULL,
  resource_id  VARCHAR(64)  NULL,
  detail_json  JSON         NULL,
  ip           VARCHAR(64)  NULL,
  trace_id     VARCHAR(64)  NULL,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_audit_resource (resource, resource_id, created_at),
  KEY idx_audit_user (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_customer (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  code         VARCHAR(64)  NOT NULL,
  name         VARCHAR(128) NOT NULL,
  short_name   VARCHAR(64)  NULL,
  contact      VARCHAR(64)  NULL,
  phone        VARCHAR(64)  NULL,
  email        VARCHAR(128) NULL,
  address      VARCHAR(255) NULL,
  tax_no       VARCHAR(64)  NULL,
  bank_name    VARCHAR(128) NULL,
  bank_account VARCHAR(64)  NULL,
  remark       VARCHAR(500) NULL,
  enabled      TINYINT(1)   NOT NULL DEFAULT 1,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at   DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_customer_code (code),
  KEY idx_customer_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_product (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  code       VARCHAR(64)  NOT NULL,
  name       VARCHAR(128) NOT NULL,
  spec       VARCHAR(128) NULL,
  unit       VARCHAR(32)  NOT NULL DEFAULT '件',
  barcode    VARCHAR(64)  NULL,
  category   VARCHAR(64)  NULL,
  remark     VARCHAR(500) NULL,
  enabled    TINYINT(1)   NOT NULL DEFAULT 1,
  created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_product_code (code),
  KEY idx_product_name (name),
  KEY idx_product_barcode (barcode)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 客户 + 商品 价格备注记忆：每种组合仅一行，保存最近一次值
CREATE TABLE md_customer_product_memory (
  id              BIGINT        NOT NULL AUTO_INCREMENT,
  customer_id     BIGINT        NOT NULL,
  product_id      BIGINT        NOT NULL,
  last_unit_price DECIMAL(18,4) NOT NULL,
  last_remark     VARCHAR(500)  NOT NULL DEFAULT '',
  last_doc_id     BIGINT        NULL,
  last_used_at    DATETIME(3)   NOT NULL,
  updated_by      BIGINT        NULL,
  created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_cpm (customer_id, product_id),
  KEY idx_cpm_product (product_id),
  CONSTRAINT fk_cpm_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id),
  CONSTRAINT fk_cpm_product  FOREIGN KEY (product_id)  REFERENCES md_product(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_type (
  id                 BIGINT       NOT NULL AUTO_INCREMENT,
  code               VARCHAR(32)  NOT NULL,
  name               VARCHAR(64)  NOT NULL,
  builtin            TINYINT(1)   NOT NULL DEFAULT 0,
  enabled            TINYINT(1)   NOT NULL DEFAULT 1,
  number_rule_json   JSON         NOT NULL,
  custom_fields_json JSON         NULL,
  sort_no            INT          NOT NULL DEFAULT 0,
  created_at         DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at         DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at         DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_doc_type_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_number_sequence (
  doc_type_id   BIGINT      NOT NULL,
  period_key    VARCHAR(32) NOT NULL, -- ALL / 2027 / 2027-01
  current_value INT         NOT NULL DEFAULT 0,
  PRIMARY KEY (doc_type_id, period_key),
  CONSTRAINT fk_seq_type FOREIGN KEY (doc_type_id) REFERENCES doc_type(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_template (
  id              BIGINT       NOT NULL AUTO_INCREMENT,
  code            VARCHAR(64)  NOT NULL,
  name            VARCHAR(128) NOT NULL,
  doc_type_id     BIGINT       NOT NULL,
  status          VARCHAR(16)  NOT NULL DEFAULT 'DRAFT', -- DRAFT / ACTIVE / INACTIVE
  current_version INT          NOT NULL DEFAULT 1,
  is_default      TINYINT(1)   NOT NULL DEFAULT 0,
  page_size       VARCHAR(16)  NOT NULL DEFAULT 'A4',
  orientation     VARCHAR(16)  NOT NULL DEFAULT 'PORTRAIT',
  default_printer VARCHAR(128) NULL,
  model_json      JSON         NOT NULL,
  created_by      BIGINT       NULL,
  created_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at      DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_template_code (code),
  KEY idx_template_type (doc_type_id, status),
  CONSTRAINT fk_tpl_type FOREIGN KEY (doc_type_id) REFERENCES doc_type(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_template_version (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  template_id  BIGINT       NOT NULL,
  version_no   INT          NOT NULL,
  model_json   JSON         NOT NULL,
  change_note  VARCHAR(500) NULL,
  created_by   BIGINT       NULL,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_tpl_version (template_id, version_no),
  CONSTRAINT fk_tplv_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_template_binding (
  id          BIGINT     NOT NULL AUTO_INCREMENT,
  template_id BIGINT     NOT NULL,
  doc_type_id BIGINT     NOT NULL,
  customer_id BIGINT     NULL, -- NULL = 该类型默认模板
  priority    INT        NOT NULL DEFAULT 100,
  is_default  TINYINT(1) NOT NULL DEFAULT 0,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_tpl_binding (doc_type_id, customer_id, priority),
  CONSTRAINT fk_tplb_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE,
  CONSTRAINT fk_tplb_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_tplb_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_clause (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  code       VARCHAR(64)  NOT NULL,
  category   VARCHAR(32)  NULL,
  title      VARCHAR(128) NOT NULL DEFAULT '',
  content    TEXT         NOT NULL,
  enabled    TINYINT(1)   NOT NULL DEFAULT 1,
  sort_no    INT          NOT NULL DEFAULT 0,
  created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_clause_code (code),
  KEY idx_clause_cat (category, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_clause_binding (
  id          BIGINT     NOT NULL AUTO_INCREMENT,
  doc_type_id BIGINT     NOT NULL,
  customer_id BIGINT     NULL, -- NULL = 该类型默认条款组
  clause_id   BIGINT     NOT NULL,
  seq_no      INT        NOT NULL DEFAULT 0,
  enabled     TINYINT(1) NOT NULL DEFAULT 1,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_clause_binding (doc_type_id, customer_id, seq_no),
  CONSTRAINT fk_clb_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_clb_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id),
  CONSTRAINT fk_clb_clause   FOREIGN KEY (clause_id) REFERENCES doc_clause(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE biz_document (
  id                    BIGINT        NOT NULL AUTO_INCREMENT,
  doc_no                VARCHAR(64)   NOT NULL,
  doc_type_id           BIGINT        NOT NULL,
  customer_id           BIGINT        NOT NULL,
  template_id           BIGINT        NULL,
  template_version      INT           NULL,
  status                VARCHAR(16)   NOT NULL DEFAULT 'DRAFT', -- DRAFT / CONFIRMED / VOID
  title                 VARCHAR(128)  NOT NULL,
  doc_date              DATE          NOT NULL,
  customer_code         VARCHAR(64)   NULL,
  customer_name         VARCHAR(128)  NOT NULL,
  customer_short_name   VARCHAR(64)   NULL,
  customer_contact      VARCHAR(64)   NULL,
  customer_phone        VARCHAR(64)   NULL,
  customer_email        VARCHAR(128)  NULL,
  customer_address      VARCHAR(255)  NULL,
  customer_tax_no       VARCHAR(64)   NULL,
  customer_bank_name    VARCHAR(128)  NULL,
  customer_bank_account VARCHAR(64)   NULL,
  total_qty             DECIMAL(18,4) NOT NULL DEFAULT 0,
  total_amount          DECIMAL(18,2) NOT NULL DEFAULT 0,
  remark                VARCHAR(1000) NULL,
  custom_fields_json    JSON          NULL,
  confirmed_at          DATETIME(3)   NULL,
  confirmed_by          BIGINT        NULL,
  voided_at             DATETIME(3)   NULL,
  voided_by             BIGINT        NULL,
  void_reason           VARCHAR(255)  NULL,
  created_by            BIGINT        NULL,
  created_by_name       VARCHAR(128)  NULL,
  created_at            DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at            DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  row_version           INT           NOT NULL DEFAULT 0,
  deleted_at            DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_doc_no (doc_type_id, doc_no),
  KEY idx_doc_customer (customer_id, doc_date),
  KEY idx_doc_status (doc_type_id, status, doc_date),
  CONSTRAINT fk_doc_type     FOREIGN KEY (doc_type_id) REFERENCES doc_type(id),
  CONSTRAINT fk_doc_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE biz_document_line (
  id           BIGINT        NOT NULL AUTO_INCREMENT,
  document_id  BIGINT        NOT NULL,
  line_no      INT           NOT NULL,
  product_id   BIGINT        NULL,
  product_code VARCHAR(64)   NULL,
  product_name VARCHAR(128)  NOT NULL DEFAULT '',
  spec         VARCHAR(128)  NULL,
  unit_name    VARCHAR(32)   NULL,
  quantity     DECIMAL(18,4) NOT NULL DEFAULT 0,
  unit_price   DECIMAL(18,4) NOT NULL DEFAULT 0,
  amount       DECIMAL(18,2) NOT NULL DEFAULT 0,
  remark       VARCHAR(500)  NULL,
  sort_no      INT           NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_line_doc (document_id, line_no),
  CONSTRAINT fk_line_document FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE biz_document_clause (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  document_id BIGINT       NOT NULL,
  clause_id   BIGINT       NULL,
  seq_no      INT          NOT NULL,
  title       VARCHAR(128) NULL,
  content     TEXT         NOT NULL,
  PRIMARY KEY (id),
  KEY idx_doc_clause (document_id, seq_no),
  CONSTRAINT fk_dclause_document FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_print_log (
  id               BIGINT       NOT NULL AUTO_INCREMENT,
  document_id      BIGINT       NOT NULL,
  template_id      BIGINT       NULL,
  template_version INT          NULL,
  user_id          BIGINT       NULL,
  copies           INT          NOT NULL DEFAULT 1,
  page_count       INT          NULL,
  result           VARCHAR(16)  NOT NULL, -- SUCCESS / FAILED
  error_message    VARCHAR(500) NULL,
  file_id          BIGINT       NULL,
  pdf_sha256       CHAR(64)     NULL,
  created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_print_doc (document_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
