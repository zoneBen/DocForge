-- +goose Up
-- 员工档案（本公司员工，含销售/仓库/老板等角色）、客户方员工/联系人、
-- 单据类型的信息字段配置（schema_json）以及单据上的员工快照字段。
-- Forward-only migration. Compensating rollback drops the new columns/tables.

CREATE TABLE md_employee (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  code       VARCHAR(64)  NOT NULL,
  name       VARCHAR(128) NOT NULL,
  role       VARCHAR(32)  NOT NULL DEFAULT '销售', -- 销售 / 仓库 / 老板 / 财务 ...
  phone      VARCHAR(64)  NULL,
  remark     VARCHAR(500) NULL,
  enabled    TINYINT(1)   NOT NULL DEFAULT 1,
  sort_no    INT          NOT NULL DEFAULT 0,
  created_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_employee_code (code),
  KEY idx_employee_name (name),
  KEY idx_employee_role (role, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_customer_employee (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  customer_id BIGINT       NOT NULL,
  name        VARCHAR(64)  NOT NULL,
  role        VARCHAR(32)  NOT NULL DEFAULT '', -- 销售 / 仓库 / 老板 / 财务 ...
  phone       VARCHAR(64)  NULL,
  email       VARCHAR(128) NULL,
  is_primary  TINYINT(1)   NOT NULL DEFAULT 0,
  remark      VARCHAR(500) NULL,
  enabled     TINYINT(1)   NOT NULL DEFAULT 1,
  sort_no     INT          NOT NULL DEFAULT 0,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_customer_employee (customer_id, enabled, sort_no),
  CONSTRAINT fk_customer_employee_customer FOREIGN KEY (customer_id) REFERENCES md_customer(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE doc_type ADD COLUMN schema_json JSON NULL;

ALTER TABLE biz_document
  ADD COLUMN employee_id BIGINT NULL,
  ADD COLUMN employee_name VARCHAR(128) NULL,
  ADD COLUMN employee_role VARCHAR(32) NULL,
  ADD COLUMN employee_phone VARCHAR(64) NULL,
  ADD COLUMN customer_employee_id BIGINT NULL,
  ADD COLUMN customer_contact_role VARCHAR(32) NULL;
