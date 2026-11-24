package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

type merchantTicketCreateInput struct {
	Title             string
	MerchantID        string
	ShopID            string
	TicketType        string
	Description       string
	MerchantName      string
	Priority          string
	ContactPhone      string
	SourceClient      string
	IsBusinessBlocked bool
	Attachments       []string
	CreatorUserID     string
	CreatorName       string
}

type fileUploadInput struct {
	ShopID         string
	BizModule      string
	BizType        string
	BizID          string
	Visibility     string
	IsInternalOnly bool
	RelationRole   string
}

type fileAssetRecord struct {
	ID               string `json:"id"`
	FileCode         string `json:"fileCode"`
	MerchantID       string `json:"merchantId"`
	ShopID           string `json:"shopId"`
	BizModule        string `json:"bizModule"`
	BizType          string `json:"bizType"`
	BizID            string `json:"bizId"`
	UploaderUserID   string `json:"uploaderUserId"`
	UploaderName     string `json:"uploaderName"`
	OriginalFileName string `json:"originalFileName"`
	StoredFileName   string `json:"storedFileName"`
	FileExt          string `json:"fileExt"`
	MimeType         string `json:"mimeType"`
	FileSize         int64  `json:"fileSize"`
	StorageProvider  string `json:"storageProvider"`
	StoragePath      string `json:"-"`
	PreviewPath      string `json:"-"`
	CoverPath        string `json:"-"`
	Status           string `json:"status"`
	Visibility       string `json:"visibility"`
	IsInternalOnly   bool   `json:"isInternalOnly"`
	PreviewURL       string `json:"previewUrl,omitempty"`
	DownloadURL      string `json:"downloadUrl,omitempty"`
	CreatedAt        string `json:"createdAt"`
}

type fileAssetLifecycleLog struct {
	ID         string `json:"id"`
	FileID     string `json:"fileId"`
	FromStatus string `json:"fromStatus"`
	ToStatus   string `json:"toStatus"`
	Reason     string `json:"reason"`
	Operator   string `json:"operator"`
	CreatedAt  string `json:"createdAt"`
}

var errInvalidTicketTransition = errors.New("invalid ticket transition")

func openDatabase() (*sql.DB, error) {
	host := envOr("MYSQL_HOST", "127.0.0.1")
	port := envOr("MYSQL_PORT", "3306")
	user := envOr("MYSQL_USER", "")
	password := envOr("MYSQL_PASSWORD", "")
	database := envOr("MYSQL_DATABASE", "")
	if user == "" || database == "" {
		return nil, fmt.Errorf("mysql env is incomplete")
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=UTC&multiStatements=true", user, password, host, port, database)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	// 连接池随生成并发上调（2026-11-24 提速）：并发 16 时最多 16 个任务同时写入状态/缓存，
	// 原 20 上限在多任务落库与普通请求叠加时容易排队；MySQL max_connections 默认 151，60 安全。
	maxOpen := envIntOr("MYSQL_MAX_OPEN_CONNS", 60)
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxOpen / 2)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func ensureSchema(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS admin_users (
  id VARCHAR(64) PRIMARY KEY,
  username VARCHAR(64) NOT NULL UNIQUE,
  password VARCHAR(255) NOT NULL,
  name VARCHAR(64) NOT NULL,
  role VARCHAR(64) NOT NULL,
  email VARCHAR(128) NOT NULL,
  phone VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_sessions (
  token VARCHAR(128) PRIMARY KEY,
  refresh_token VARCHAR(128) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  expires_at DATETIME NOT NULL,
  refresh_expires_at DATETIME NOT NULL,
  revoked_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_admin_sessions_user_id (user_id),
  INDEX idx_admin_sessions_expires_at (expires_at),
  INDEX idx_admin_sessions_refresh_token (refresh_token)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_users (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  merchant_name VARCHAR(128) NOT NULL,
  merchant_no VARCHAR(64) NOT NULL DEFAULT '',
  merchant_status VARCHAR(32) NOT NULL DEFAULT 'active',
  contact_name VARCHAR(64) NOT NULL DEFAULT '',
  contact_phone VARCHAR(32) NOT NULL DEFAULT '',
  primary_shop_id VARCHAR(64) NOT NULL DEFAULT '',
  primary_shop_name VARCHAR(128) NOT NULL DEFAULT '',
  username VARCHAR(64) NOT NULL UNIQUE,
  password VARCHAR(255) NOT NULL,
  display_name VARCHAR(64) NOT NULL,
  role_code VARCHAR(64) NOT NULL,
  email VARCHAR(128) NOT NULL,
  phone VARCHAR(32) NOT NULL,
  status VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_merchant_users_merchant_id (merchant_id),
  INDEX idx_merchant_users_role_code (role_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchants (
  id VARCHAR(64) PRIMARY KEY,
  merchant_no VARCHAR(64) NOT NULL UNIQUE,
  merchant_name VARCHAR(128) NOT NULL,
  status VARCHAR(32) NOT NULL,
  plan_type VARCHAR(64) NOT NULL,
  contact_name VARCHAR(64) NOT NULL,
  contact_phone VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_merchants_status (status),
  INDEX idx_merchants_name (merchant_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS shops (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  jd_shop_id VARCHAR(64) NOT NULL,
  shop_name VARCHAR(128) NOT NULL,
  shop_type VARCHAR(32) NOT NULL,
  status VARCHAR(32) NOT NULL,
  bind_status VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_shops_merchant_jd_shop (merchant_id, jd_shop_id),
  INDEX idx_shops_merchant_id (merchant_id),
  INDEX idx_shops_status (status),
  INDEX idx_shops_bind_status (bind_status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_tags (
  id VARCHAR(64) PRIMARY KEY,
  tag_code VARCHAR(64) NOT NULL UNIQUE,
  tag_name VARCHAR(128) NOT NULL,
  tag_group VARCHAR(64) NOT NULL,
  color VARCHAR(32) NOT NULL,
  description TEXT NOT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_merchant_tags_tag_group (tag_group),
  INDEX idx_merchant_tags_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_tag_bindings (
  id VARCHAR(64) PRIMARY KEY,
  tag_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_merchant_tag_binding (tag_id, user_id),
  INDEX idx_merchant_tag_bindings_tag_id (tag_id),
  INDEX idx_merchant_tag_bindings_merchant_id (merchant_id),
  INDEX idx_merchant_tag_bindings_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_sessions (
  token VARCHAR(128) PRIMARY KEY,
  refresh_token VARCHAR(128) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  expires_at DATETIME NOT NULL,
  refresh_expires_at DATETIME NOT NULL,
  revoked_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_merchant_sessions_user_id (user_id),
  INDEX idx_merchant_sessions_expires_at (expires_at),
  INDEX idx_merchant_sessions_refresh_token (refresh_token)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS wx_miniprogram_bindings (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  open_id VARCHAR(64) NOT NULL,
  union_id VARCHAR(64) NOT NULL DEFAULT '',
  phone VARCHAR(255) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'active',
  bind_source VARCHAR(16) NOT NULL DEFAULT 'phone',
  bound_at DATETIME NOT NULL,
  last_login_at DATETIME NULL,
  revoked_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  active_user_id VARCHAR(64) GENERATED ALWAYS AS (IF(status = 'active', user_id, NULL)) STORED,
  UNIQUE KEY uk_wx_open_id (open_id),
  UNIQUE KEY uk_wx_active_user (active_user_id),
  INDEX idx_wx_user_status (user_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS password_reset_tokens (
  id VARCHAR(64) PRIMARY KEY,
  subject_type VARCHAR(32) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  token VARCHAR(128) NOT NULL UNIQUE,
  expires_at DATETIME NOT NULL,
  used_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_password_reset_tokens_subject (subject_type, user_id),
  INDEX idx_password_reset_tokens_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_audit_logs (
  id VARCHAR(64) PRIMARY KEY,
  actor_user_id VARCHAR(64) NOT NULL,
  actor_username VARCHAR(64) NOT NULL,
  actor_role VARCHAR(64) NOT NULL,
  action VARCHAR(64) NOT NULL,
  target_type VARCHAR(64) NOT NULL,
  target_id VARCHAR(128) NOT NULL,
  summary VARCHAR(255) NOT NULL,
  detail_json JSON NULL,
  ip_address VARCHAR(64) NOT NULL,
  user_agent VARCHAR(255) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_admin_audit_logs_actor_user_id (actor_user_id),
  INDEX idx_admin_audit_logs_action (action),
  INDEX idx_admin_audit_logs_target_type (target_type),
  INDEX idx_admin_audit_logs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS notification_templates (
  id VARCHAR(64) PRIMARY KEY,
  template_code VARCHAR(64) NOT NULL,
  template_name VARCHAR(128) NOT NULL,
  event_code VARCHAR(64) NOT NULL,
  channel VARCHAR(32) NOT NULL,
  title_template VARCHAR(255) NOT NULL,
  content_template TEXT NOT NULL,
  variables_json JSON NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_notification_template_code_channel (template_code, channel),
  INDEX idx_notification_templates_event_code (event_code),
  INDEX idx_notification_templates_channel (channel),
  INDEX idx_notification_templates_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS notifications (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  biz_type VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  channel VARCHAR(32) NOT NULL,
  category VARCHAR(32) NOT NULL DEFAULT 'business',
  title VARCHAR(255) NOT NULL,
  content TEXT NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'unread',
  priority VARCHAR(32) NOT NULL DEFAULT 'normal',
  action_path VARCHAR(255) NOT NULL DEFAULT '',
  action_label VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  read_at DATETIME NULL,
  INDEX idx_notifications_user_status (user_id, status),
  INDEX idx_notifications_user_category (user_id, category),
  INDEX idx_notifications_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS knowledge_documents (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  industry_code VARCHAR(64) NOT NULL,
  title VARCHAR(255) NOT NULL,
  content MEDIUMTEXT NOT NULL,
  tags_json JSON NULL,
  source_type VARCHAR(64) NOT NULL,
  source_ref VARCHAR(255) NOT NULL,
  version_no INT NOT NULL DEFAULT 1,
  trust_level VARCHAR(32) NOT NULL,
  visibility VARCHAR(32) NOT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_knowledge_documents_scope (scope_type, scope_id),
  INDEX idx_knowledge_documents_industry_code (industry_code),
  INDEX idx_knowledge_documents_is_active (is_active),
  INDEX idx_knowledge_documents_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS knowledge_chunks (
  id VARCHAR(64) PRIMARY KEY,
  knowledge_id VARCHAR(64) NOT NULL,
  chunk_index INT NOT NULL,
  content_chunk TEXT NOT NULL,
  token_count INT NOT NULL DEFAULT 0,
  keywords_json JSON NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_knowledge_chunk (knowledge_id, chunk_index),
  INDEX idx_knowledge_chunks_knowledge_id (knowledge_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS training_samples (
  id VARCHAR(64) PRIMARY KEY,
  sample_code VARCHAR(64) NOT NULL UNIQUE,
  biz_module VARCHAR(64) NOT NULL,
  industry_code VARCHAR(64) NOT NULL,
  merchant_scope_type VARCHAR(32) NOT NULL,
  merchant_scope_id VARCHAR(64) NOT NULL,
  input_json MEDIUMTEXT NOT NULL,
  expected_output_json MEDIUMTEXT NOT NULL,
  reference_output_json MEDIUMTEXT NOT NULL,
  quality_score INT NOT NULL DEFAULT 0,
  sensitivity_level VARCHAR(32) NOT NULL,
  trainable_flag TINYINT(1) NOT NULL DEFAULT 0,
  review_status VARCHAR(32) NOT NULL,
  review_comment TEXT NOT NULL,
  source_type VARCHAR(64) NOT NULL,
  source_ref VARCHAR(255) NOT NULL,
  version_no INT NOT NULL DEFAULT 1,
  created_by VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_training_samples_biz_module (biz_module),
  INDEX idx_training_samples_industry_code (industry_code),
  INDEX idx_training_samples_scope (merchant_scope_type, merchant_scope_id),
  INDEX idx_training_samples_review_status (review_status),
  INDEX idx_training_samples_trainable_flag (trainable_flag),
  INDEX idx_training_samples_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sample_labels (
  id VARCHAR(64) PRIMARY KEY,
  sample_id VARCHAR(64) NOT NULL,
  label_type VARCHAR(32) NOT NULL,
  label_code VARCHAR(64) NOT NULL,
  label_name VARCHAR(128) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_sample_labels_sample_id (sample_id),
  INDEX idx_sample_labels_label_code (label_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sample_reviews (
  id VARCHAR(64) PRIMARY KEY,
  sample_id VARCHAR(64) NOT NULL,
  reviewer_id VARCHAR(64) NOT NULL,
  review_status VARCHAR(32) NOT NULL,
  review_comment TEXT NOT NULL,
  quality_score INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  INDEX idx_sample_reviews_sample_id (sample_id),
  INDEX idx_sample_reviews_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS evaluation_sets (
  id VARCHAR(64) PRIMARY KEY,
  set_code VARCHAR(64) NOT NULL UNIQUE,
  set_name VARCHAR(128) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  industry_code VARCHAR(64) NOT NULL,
  description TEXT NOT NULL,
  status VARCHAR(32) NOT NULL,
  created_by VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_evaluation_sets_biz_module (biz_module),
  INDEX idx_evaluation_sets_industry_code (industry_code),
  INDEX idx_evaluation_sets_status (status),
  INDEX idx_evaluation_sets_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS evaluation_set_items (
  id VARCHAR(64) PRIMARY KEY,
  evaluation_set_id VARCHAR(64) NOT NULL,
  sample_id VARCHAR(64) NOT NULL,
  sort_order INT NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_evaluation_set_sample (evaluation_set_id, sample_id),
  INDEX idx_evaluation_set_items_set_id (evaluation_set_id),
  INDEX idx_evaluation_set_items_sample_id (sample_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS evaluation_runs (
  id VARCHAR(64) PRIMARY KEY,
  target_type VARCHAR(64) NOT NULL,
  target_ref VARCHAR(255) NOT NULL,
  evaluation_set_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  score_json JSON NULL,
  cost_json JSON NULL,
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  created_by VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_evaluation_runs_set_id (evaluation_set_id),
  INDEX idx_evaluation_runs_status (status),
  INDEX idx_evaluation_runs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS evaluation_run_results (
  id VARCHAR(64) PRIMARY KEY,
  evaluation_run_id VARCHAR(64) NOT NULL,
  sample_id VARCHAR(64) NOT NULL,
  actual_output_json MEDIUMTEXT NOT NULL,
  score_json JSON NULL,
  cost_json JSON NULL,
  error_message TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_evaluation_run_results_run_id (evaluation_run_id),
  INDEX idx_evaluation_run_results_sample_id (sample_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS file_assets (
  id VARCHAR(64) PRIMARY KEY,
  file_code VARCHAR(64) NOT NULL UNIQUE,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  biz_type VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  uploader_user_id VARCHAR(64) NOT NULL,
  uploader_name VARCHAR(64) NOT NULL,
  original_file_name VARCHAR(255) NOT NULL,
  stored_file_name VARCHAR(255) NOT NULL,
  file_ext VARCHAR(32) NOT NULL,
  mime_type VARCHAR(128) NOT NULL,
  file_size BIGINT NOT NULL,
  storage_provider VARCHAR(32) NOT NULL,
  storage_path VARCHAR(512) NOT NULL,
  preview_path VARCHAR(512) NOT NULL,
  cover_path VARCHAR(512) NOT NULL,
  status VARCHAR(32) NOT NULL,
  visibility VARCHAR(32) NOT NULL,
  is_internal_only TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_file_assets_merchant_id (merchant_id),
  INDEX idx_file_assets_biz (biz_module, biz_type, biz_id),
  INDEX idx_file_assets_uploader (uploader_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS file_asset_relations (
  id VARCHAR(64) PRIMARY KEY,
  file_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  biz_type VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  relation_role VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_file_relation (file_id, biz_module, biz_type, biz_id, relation_role),
  INDEX idx_file_asset_relations_biz (biz_module, biz_type, biz_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS file_access_logs (
  id VARCHAR(64) PRIMARY KEY,
  file_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  action_type VARCHAR(32) NOT NULL,
  client_type VARCHAR(32) NOT NULL,
  ip VARCHAR(64) NOT NULL,
  user_agent VARCHAR(255) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_file_access_logs_file_id (file_id),
  INDEX idx_file_access_logs_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS file_lifecycle_logs (
  id VARCHAR(64) PRIMARY KEY,
  file_id VARCHAR(64) NOT NULL,
  from_status VARCHAR(32) NOT NULL,
  to_status VARCHAR(32) NOT NULL,
  reason VARCHAR(255) NOT NULL,
  operator_name VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_file_lifecycle_logs_file_id (file_id),
  INDEX idx_file_lifecycle_logs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS data_field_mappings (
  id VARCHAR(64) PRIMARY KEY,
  source_type VARCHAR(64) NOT NULL,
  source_field_name VARCHAR(128) NOT NULL,
  standard_field_name VARCHAR(64) NOT NULL,
  data_type VARCHAR(32) NOT NULL,
  transform_rule VARCHAR(64) NOT NULL,
  is_required TINYINT(1) NOT NULL DEFAULT 0,
  is_kept TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_data_field_mapping (source_type, source_field_name),
  INDEX idx_data_field_mappings_standard (standard_field_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS tickets (
  id VARCHAR(64) PRIMARY KEY,
  ticket_no VARCHAR(64) NOT NULL UNIQUE,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  creator_name VARCHAR(64) NOT NULL,
  creator_user_id VARCHAR(64) NOT NULL,
  ticket_type VARCHAR(64) NOT NULL,
  title VARCHAR(255) NOT NULL,
  merchant_name VARCHAR(128) NOT NULL,
  priority VARCHAR(32) NOT NULL,
  status VARCHAR(32) NOT NULL,
  assignee_name VARCHAR(64) NOT NULL,
  description TEXT NOT NULL,
  contact_phone VARCHAR(32) NOT NULL,
  source_client VARCHAR(32) NOT NULL,
  is_business_blocked TINYINT(1) NOT NULL DEFAULT 0,
  reopen_count INT NOT NULL DEFAULT 0,
  urge_count INT NOT NULL DEFAULT 0,
  attachments_json JSON NOT NULL,
  sla_json JSON NOT NULL,
  internal_note_draft TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_tickets_merchant_id (merchant_id),
  INDEX idx_tickets_shop_id (shop_id),
  INDEX idx_tickets_creator_user_id (creator_user_id),
  INDEX idx_tickets_status (status),
  INDEX idx_tickets_priority (priority),
  INDEX idx_tickets_assignee_name (assignee_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ticket_timelines (
  id VARCHAR(64) PRIMARY KEY,
  ticket_id VARCHAR(64) NOT NULL,
  label VARCHAR(32) NOT NULL,
  content TEXT NOT NULL,
  sort_order INT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ticket_timelines_ticket_id (ticket_id),
  INDEX idx_ticket_timelines_sort_order (sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ticket_internal_notes (
  id VARCHAR(64) PRIMARY KEY,
  ticket_id VARCHAR(64) NOT NULL,
  content TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  author VARCHAR(64) NOT NULL,
  INDEX idx_ticket_internal_notes_ticket_id (ticket_id),
  INDEX idx_ticket_internal_notes_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ticket_messages (
  id VARCHAR(64) PRIMARY KEY,
  ticket_id VARCHAR(64) NOT NULL,
  sender_type VARCHAR(32) NOT NULL,
  sender_name VARCHAR(64) NOT NULL,
  message_type VARCHAR(32) NOT NULL,
  content TEXT NOT NULL,
  attachments_json JSON NOT NULL,
  is_public TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  INDEX idx_ticket_messages_ticket_id (ticket_id),
  INDEX idx_ticket_messages_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ticket_assign_logs (
  id VARCHAR(64) PRIMARY KEY,
  ticket_id VARCHAR(64) NOT NULL,
  from_assignee_name VARCHAR(64) NOT NULL,
  to_assignee_name VARCHAR(64) NOT NULL,
  operator_name VARCHAR(64) NOT NULL,
  reason TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ticket_assign_logs_ticket_id (ticket_id),
  INDEX idx_ticket_assign_logs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ticket_status_logs (
  id VARCHAR(64) PRIMARY KEY,
  ticket_id VARCHAR(64) NOT NULL,
  from_status VARCHAR(32) NOT NULL,
  to_status VARCHAR(32) NOT NULL,
  operator_name VARCHAR(64) NOT NULL,
  reason TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ticket_status_logs_ticket_id (ticket_id),
  INDEX idx_ticket_status_logs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflows (
  id VARCHAR(64) PRIMARY KEY,
  workflow_code VARCHAR(64) NOT NULL DEFAULT '',
  biz_module VARCHAR(64) NOT NULL DEFAULT '',
  request_type VARCHAR(64) NOT NULL DEFAULT '',
  workflow_name VARCHAR(255) NOT NULL,
  category VARCHAR(64) NOT NULL,
  version VARCHAR(64) NOT NULL,
  runtime VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  match_priority INT NOT NULL DEFAULT 100,
  updated_at DATETIME NOT NULL,
  INDEX idx_workflows_workflow_code (workflow_code),
  INDEX idx_workflows_biz_module (biz_module),
  INDEX idx_workflows_request_type (request_type),
  INDEX idx_workflows_status (status),
  INDEX idx_workflows_category (category)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS business_entries (
  id VARCHAR(64) PRIMARY KEY,
  entry_code VARCHAR(64) NOT NULL,
  route_path VARCHAR(64) NOT NULL,
  entry_name VARCHAR(128) NOT NULL,
  description TEXT NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  request_type VARCHAR(64) NOT NULL,
  default_title VARCHAR(128) NOT NULL,
  bound_workflow_id VARCHAR(64) NOT NULL,
  bound_workflow_version_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  allow_upload TINYINT(1) NOT NULL DEFAULT 1,
  sort_no INT NOT NULL DEFAULT 100,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_business_entries_code (entry_code),
  INDEX idx_business_entries_route_path (route_path),
  INDEX idx_business_entries_status (status),
  INDEX idx_business_entries_sort_no (sort_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_versions (
  id VARCHAR(64) PRIMARY KEY,
  workflow_id VARCHAR(64) NOT NULL,
  version_no VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  definition_json JSON NOT NULL,
  change_log TEXT NOT NULL,
  created_by VARCHAR(64) NOT NULL,
  reviewed_by VARCHAR(64) NOT NULL,
  published_by VARCHAR(64) NOT NULL,
  published_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_workflow_version (workflow_id, version_no),
  INDEX idx_workflow_versions_workflow_id (workflow_id),
  INDEX idx_workflow_versions_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_node_templates (
  id VARCHAR(64) PRIMARY KEY,
  template_code VARCHAR(64) NOT NULL,
  template_name VARCHAR(128) NOT NULL,
  node_type VARCHAR(64) NOT NULL,
  category VARCHAR(64) NOT NULL,
  description TEXT NOT NULL,
  default_config_json JSON NOT NULL,
  input_schema_json JSON NOT NULL,
  output_schema_json JSON NOT NULL,
  applicable_scopes_json JSON NOT NULL,
  industry_codes_json JSON NOT NULL,
  risk_level VARCHAR(32) NOT NULL,
  cost_level VARCHAR(32) NOT NULL,
  is_built_in TINYINT(1) NOT NULL DEFAULT 0,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_by VARCHAR(64) NOT NULL,
  updated_by VARCHAR(64) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_workflow_node_template_code (template_code),
  INDEX idx_workflow_node_templates_node_type (node_type),
  INDEX idx_workflow_node_templates_category (category),
  INDEX idx_workflow_node_templates_risk_level (risk_level),
  INDEX idx_workflow_node_templates_is_active (is_active),
  INDEX idx_workflow_node_templates_updated_at (updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_reviews (
  id VARCHAR(64) PRIMARY KEY,
  workflow_version_id VARCHAR(64) NOT NULL,
  reviewer_name VARCHAR(64) NOT NULL,
  review_status VARCHAR(32) NOT NULL,
  review_comment TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_workflow_reviews_version_id (workflow_version_id),
  INDEX idx_workflow_reviews_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_test_runs (
  id VARCHAR(64) PRIMARY KEY,
  workflow_version_id VARCHAR(64) NOT NULL,
  run_title VARCHAR(128) NOT NULL DEFAULT '',
  test_type VARCHAR(64) NOT NULL,
  input_type VARCHAR(32) NOT NULL DEFAULT 'text',
  ocr_enabled TINYINT(1) NOT NULL DEFAULT 0,
  ocr_engine_type VARCHAR(32) NOT NULL DEFAULT '',
  test_status VARCHAR(32) NOT NULL,
  summary TEXT NOT NULL,
  asset_ids_json JSON NULL,
  raw_block_count INT NOT NULL DEFAULT 0,
  recognized_item_count INT NOT NULL DEFAULT 0,
  evaluation_status VARCHAR(32) NOT NULL DEFAULT '',
  evaluation_comment TEXT NULL,
  workflow_run_id VARCHAR(64) NOT NULL DEFAULT '',
  expected_text TEXT NULL,
  actual_text LONGTEXT NULL,
  assertion_status VARCHAR(32) NOT NULL DEFAULT '',
  assertion_summary TEXT NULL,
  operator_user_id VARCHAR(64) NOT NULL DEFAULT '',
  operator_name VARCHAR(64) NOT NULL,
  updated_at DATETIME NULL,
  finished_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_workflow_test_runs_version_id (workflow_version_id),
  INDEX idx_workflow_test_runs_created_at (created_at),
  INDEX idx_workflow_test_runs_test_status (test_status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_test_ocr_blocks (
  id VARCHAR(64) PRIMARY KEY,
  test_run_id VARCHAR(64) NOT NULL,
  asset_id VARCHAR(64) NOT NULL DEFAULT '',
  text_content LONGTEXT NOT NULL,
  confidence_score DECIMAL(10,4) NOT NULL DEFAULT 0,
  bbox_json JSON NOT NULL,
  metadata_json JSON NULL,
  line_index INT NOT NULL DEFAULT 0,
  paragraph_index INT NOT NULL DEFAULT 0,
  block_order_no INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  INDEX idx_workflow_test_ocr_blocks_run_id (test_run_id),
  INDEX idx_workflow_test_ocr_blocks_asset_id (asset_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_test_recognized_items (
  id VARCHAR(64) PRIMARY KEY,
  test_run_id VARCHAR(64) NOT NULL,
  asset_id VARCHAR(64) NOT NULL DEFAULT '',
  domain_code VARCHAR(64) NOT NULL DEFAULT '',
  metric_code VARCHAR(64) NOT NULL,
  metric_title VARCHAR(128) NOT NULL,
  biz_date DATE NOT NULL,
  value_text VARCHAR(255) NOT NULL,
  unit VARCHAR(32) NOT NULL DEFAULT '',
  source_type VARCHAR(64) NOT NULL,
  source_method VARCHAR(32) NOT NULL DEFAULT 'ocr_local',
  confidence_score DECIMAL(10,4) NOT NULL DEFAULT 0,
  inferred TINYINT(1) NOT NULL DEFAULT 0,
  needs_review TINYINT(1) NOT NULL DEFAULT 1,
  raw_block_ids_json JSON NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_workflow_test_recognized_items_run_id (test_run_id),
  INDEX idx_workflow_test_recognized_items_metric_code (metric_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_runs (
  id VARCHAR(64) PRIMARY KEY,
  request_id VARCHAR(64) NOT NULL UNIQUE,
  business_entry_id VARCHAR(64) NOT NULL,
  business_entry_code VARCHAR(64) NOT NULL,
  workflow_id VARCHAR(64) NOT NULL,
  workflow_version_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  trigger_user_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  input_json JSON NOT NULL,
  output_json JSON NOT NULL,
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  error_message TEXT NOT NULL,
  total_tokens INT NOT NULL DEFAULT 0,
  total_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  INDEX idx_workflow_runs_workflow_id (workflow_id),
  INDEX idx_workflow_runs_business_entry_id (business_entry_id),
  INDEX idx_workflow_runs_business_entry_code (business_entry_code),
  INDEX idx_workflow_runs_version_id (workflow_version_id),
  INDEX idx_workflow_runs_merchant_id (merchant_id),
  INDEX idx_workflow_runs_status (status),
  INDEX idx_workflow_runs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS workflow_node_runs (
  id VARCHAR(96) PRIMARY KEY,
  workflow_run_id VARCHAR(64) NOT NULL,
  step_no INT NOT NULL DEFAULT 0,
  node_code VARCHAR(64) NOT NULL,
  node_type VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  input_json JSON NOT NULL,
  output_json JSON NOT NULL,
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  latency_ms BIGINT NOT NULL DEFAULT 0,
  token_usage_json JSON NOT NULL,
  cost_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  error_message TEXT NOT NULL,
  INDEX idx_workflow_node_runs_run_id (workflow_run_id),
  INDEX idx_workflow_node_runs_status (status),
  INDEX idx_workflow_node_runs_started_at (started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_requests (
  id VARCHAR(64) PRIMARY KEY,
  request_id VARCHAR(64) NOT NULL UNIQUE,
  client_type VARCHAR(32) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  workflow_id VARCHAR(64) NOT NULL,
  workflow_run_id VARCHAR(64) NOT NULL,
  node_id VARCHAR(64) NOT NULL,
  model_preset VARCHAR(64) NOT NULL,
  model_name VARCHAR(128) NOT NULL,
  status VARCHAR(32) NOT NULL,
  stream TINYINT(1) NOT NULL DEFAULT 0,
  output_payload_json JSON NOT NULL,
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  latency_ms BIGINT NOT NULL DEFAULT 0,
  error_message TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_requests_merchant_id (merchant_id),
  INDEX idx_ai_requests_user_id (user_id),
  INDEX idx_ai_requests_biz_module (biz_module),
  INDEX idx_ai_requests_status (status),
  INDEX idx_ai_requests_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_request_usage (
  id VARCHAR(64) PRIMARY KEY,
  request_id VARCHAR(64) NOT NULL UNIQUE,
  prompt_tokens INT NOT NULL DEFAULT 0,
  completion_tokens INT NOT NULL DEFAULT 0,
  total_tokens INT NOT NULL DEFAULT 0,
  input_unit_price DECIMAL(18,6) NOT NULL DEFAULT 0,
  output_unit_price DECIMAL(18,6) NOT NULL DEFAULT 0,
  estimated_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  settlement_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_request_usage_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_provider_api_keys (
  id VARCHAR(64) PRIMARY KEY,
  provider_code VARCHAR(64) NOT NULL,
  key_name VARCHAR(128) NOT NULL,
  api_key_value TEXT NOT NULL,
  base_url VARCHAR(255) NOT NULL DEFAULT '',
  default_model_name VARCHAR(128) NOT NULL DEFAULT '',
  priority INT NOT NULL DEFAULT 100,
  is_backup TINYINT(1) NOT NULL DEFAULT 0,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  last_used_at DATETIME NULL,
  last_failed_at DATETIME NULL,
  last_error VARCHAR(255) NOT NULL DEFAULT '',
  consecutive_failures INT NOT NULL DEFAULT 0,
  total_failures INT NOT NULL DEFAULT 0,
  notes VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_ai_provider_api_keys_name (provider_code, key_name),
  INDEX idx_ai_provider_api_keys_provider (provider_code, is_active, priority),
  INDEX idx_ai_provider_api_keys_failures (provider_code, consecutive_failures)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_model_configs (
  id VARCHAR(64) PRIMARY KEY,
  provider_code VARCHAR(64) NOT NULL,
  model_name VARCHAR(128) NOT NULL UNIQUE,
  display_name VARCHAR(128) NOT NULL,
  input_unit_price DECIMAL(18,6) NOT NULL DEFAULT 0,
  output_unit_price DECIMAL(18,6) NOT NULL DEFAULT 0,
  max_context_tokens INT NOT NULL DEFAULT 0,
  supports_stream TINYINT(1) NOT NULL DEFAULT 0,
  supports_tools TINYINT(1) NOT NULL DEFAULT 0,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_ai_model_configs_provider_code (provider_code),
  INDEX idx_ai_model_configs_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_model_presets (
  id VARCHAR(64) PRIMARY KEY,
  preset_code VARCHAR(64) NOT NULL UNIQUE,
  preset_name VARCHAR(128) NOT NULL,
  default_model_name VARCHAR(128) NOT NULL,
  temperature DECIMAL(8,4) NOT NULL DEFAULT 0.3000,
  max_tokens INT NOT NULL DEFAULT 1024,
  timeout_ms INT NOT NULL DEFAULT 60000,
  retry_limit INT NOT NULL DEFAULT 1,
  fallback_model_name VARCHAR(128) NOT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_ai_model_presets_default_model_name (default_model_name),
  INDEX idx_ai_model_presets_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_platform_risk_policies (
  id VARCHAR(64) PRIMARY KEY,
  policy_code VARCHAR(64) NOT NULL UNIQUE,
  policy_name VARCHAR(128) NOT NULL,
  token_soft_limit INT NOT NULL DEFAULT 0,
  token_critical_limit INT NOT NULL DEFAULT 0,
  monthly_cost_soft_limit DECIMAL(18,6) NOT NULL DEFAULT 0,
  monthly_cost_critical_limit DECIMAL(18,6) NOT NULL DEFAULT 0,
  risk_delay_ms INT NOT NULL DEFAULT 0,
  low_cost_model_name VARCHAR(128) NOT NULL DEFAULT '',
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_ai_platform_risk_policies_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_usage_daily_stats (
  id VARCHAR(128) PRIMARY KEY,
  stat_date DATE NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  model_name VARCHAR(128) NOT NULL,
  request_count INT NOT NULL DEFAULT 0,
  total_tokens INT NOT NULL DEFAULT 0,
  total_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_ai_usage_daily_stats (stat_date, merchant_id, shop_id, user_id, biz_module, model_name),
  INDEX idx_ai_usage_daily_stats_merchant_id (merchant_id),
  INDEX idx_ai_usage_daily_stats_user_id (user_id),
  INDEX idx_ai_usage_daily_stats_biz_module (biz_module)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_quota_rules (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  daily_request_limit INT NOT NULL DEFAULT 0,
  daily_token_limit INT NOT NULL DEFAULT 0,
  monthly_cost_limit DECIMAL(18,6) NOT NULL DEFAULT 0,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_quota_rules_scope (scope_type, scope_id),
  INDEX idx_ai_quota_rules_biz_module (biz_module)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS plan_definitions (
  id VARCHAR(64) PRIMARY KEY,
  plan_code VARCHAR(64) NOT NULL UNIQUE,
  plan_name VARCHAR(128) NOT NULL,
  plan_level VARCHAR(32) NOT NULL,
  monthly_request_limit INT NOT NULL DEFAULT 0,
  monthly_token_limit BIGINT NOT NULL DEFAULT 0,
  monthly_cost_limit DECIMAL(18,6) NOT NULL DEFAULT 0,
  max_shop_count INT NOT NULL DEFAULT 1,
  allow_advanced_workflow TINYINT(1) NOT NULL DEFAULT 0,
  allow_premium_model TINYINT(1) NOT NULL DEFAULT 0,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_plan_definitions_level (plan_level),
  INDEX idx_plan_definitions_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_plans (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  plan_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  started_at DATETIME NOT NULL,
  expired_at DATETIME NULL,
  auto_renew TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_merchant_plans_merchant_id (merchant_id),
  INDEX idx_merchant_plans_plan_id (plan_id),
  INDEX idx_merchant_plans_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_quota_accounts (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  quota_type VARCHAR(32) NOT NULL,
  total_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  used_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  remaining_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  period_type VARCHAR(32) NOT NULL,
  period_start DATE NOT NULL,
  period_end DATE NOT NULL,
  updated_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_ai_quota_accounts_scope (scope_type, scope_id, quota_type, period_type, period_start, period_end),
  INDEX idx_ai_quota_accounts_scope (scope_type, scope_id),
  INDEX idx_ai_quota_accounts_quota_type (quota_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_quota_transactions (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  workflow_run_id VARCHAR(64) NOT NULL,
  transaction_type VARCHAR(32) NOT NULL,
  quota_type VARCHAR(32) NOT NULL,
  amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  before_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  after_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_quota_transactions_scope (scope_type, scope_id),
  INDEX idx_ai_quota_transactions_request_id (request_id),
  INDEX idx_ai_quota_transactions_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_billing_ledger (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  request_id VARCHAR(64) NOT NULL UNIQUE,
  workflow_run_id VARCHAR(64) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  model_name VARCHAR(128) NOT NULL,
  total_tokens INT NOT NULL DEFAULT 0,
  estimated_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  settlement_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  billing_status VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_billing_ledger_merchant_id (merchant_id),
  INDEX idx_ai_billing_ledger_model_name (model_name),
  INDEX idx_ai_billing_ledger_biz_module (biz_module),
  INDEX idx_ai_billing_ledger_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_budget_rules (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  budget_type VARCHAR(32) NOT NULL,
  budget_amount DECIMAL(18,6) NOT NULL DEFAULT 0,
  warn_threshold_json JSON NOT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_ai_budget_rules_scope (scope_type, scope_id),
  INDEX idx_ai_budget_rules_budget_type (budget_type),
  INDEX idx_ai_budget_rules_is_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_budget_alerts (
  id VARCHAR(64) PRIMARY KEY,
  scope_type VARCHAR(32) NOT NULL,
  scope_id VARCHAR(64) NOT NULL,
  budget_rule_id VARCHAR(64) NOT NULL,
  alert_level VARCHAR(32) NOT NULL,
  message VARCHAR(255) NOT NULL,
  status VARCHAR(32) NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_ai_budget_alerts_scope (scope_type, scope_id),
  INDEX idx_ai_budget_alerts_budget_rule_id (budget_rule_id),
  INDEX idx_ai_budget_alerts_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_preset_access_rules (
  id VARCHAR(64) PRIMARY KEY,
  subject_type VARCHAR(32) NOT NULL,
  subject_code VARCHAR(64) NOT NULL,
  preset_code VARCHAR(64) NOT NULL,
  effect VARCHAR(16) NOT NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_ai_preset_access_rule (subject_type, subject_code, preset_code, effect),
  INDEX idx_ai_preset_access_preset_code (preset_code),
  INDEX idx_ai_preset_access_subject (subject_type, subject_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_processing_jobs (
  id VARCHAR(64) PRIMARY KEY,
  request_id VARCHAR(64) NOT NULL UNIQUE,
  client_type VARCHAR(32) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  job_name VARCHAR(128) NOT NULL,
  biz_module VARCHAR(64) NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  input_payload_json JSON NOT NULL,
  final_output_json JSON NOT NULL,
  stage_count INT NOT NULL DEFAULT 0,
  total_tokens INT NOT NULL DEFAULT 0,
  total_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  error_message TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  INDEX idx_ai_processing_jobs_user_id (user_id),
  INDEX idx_ai_processing_jobs_merchant_id (merchant_id),
  INDEX idx_ai_processing_jobs_biz_module (biz_module),
  INDEX idx_ai_processing_jobs_status (status),
  INDEX idx_ai_processing_jobs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_processing_steps (
  id VARCHAR(96) PRIMARY KEY,
  job_id VARCHAR(64) NOT NULL,
  step_no INT NOT NULL,
  stage_name VARCHAR(64) NOT NULL,
  model_preset VARCHAR(64) NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  model_name VARCHAR(128) NOT NULL,
  status VARCHAR(32) NOT NULL,
  input_excerpt TEXT NOT NULL,
  output_excerpt TEXT NOT NULL,
  prompt_tokens INT NOT NULL DEFAULT 0,
  completion_tokens INT NOT NULL DEFAULT 0,
  total_tokens INT NOT NULL DEFAULT 0,
  estimated_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  latency_ms BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_ai_processing_steps_job_step (job_id, step_no),
  INDEX idx_ai_processing_steps_request_id (request_id),
  INDEX idx_ai_processing_steps_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS reports (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  report_type VARCHAR(64) NOT NULL,
  report_title VARCHAR(255) NOT NULL,
  data_snapshot_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  detail_json JSON NOT NULL,
  generated_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_reports_user_shop (user_id, shop_id),
  INDEX idx_reports_snapshot_id (data_snapshot_id),
  INDEX idx_reports_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS operation_plans (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  plan_type VARCHAR(64) NOT NULL,
  period_key VARCHAR(64) NOT NULL DEFAULT '',
  version INT NOT NULL DEFAULT 1,
  root_plan_id VARCHAR(64) NOT NULL DEFAULT '',
  supersedes_plan_id VARCHAR(64) NOT NULL DEFAULT '',
  parent_plan_id VARCHAR(64) NOT NULL DEFAULT '',
  plan_summary TEXT NULL,
  goals_json LONGTEXT NULL,
  resources_json LONGTEXT NULL,
  plan_risks_json LONGTEXT NULL,
  receipt_requirements_json LONGTEXT NULL,
  source_analysis_json LONGTEXT NULL,
  adjustment_note TEXT NULL,
  plan_title VARCHAR(255) NOT NULL,
  source_report_id VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  detail_json JSON NOT NULL,
  generated_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_operation_plans_user_shop (user_id, shop_id),
  INDEX idx_operation_plans_shop_period (shop_id, plan_type, period_key),
  INDEX idx_operation_plans_report_id (source_report_id),
  INDEX idx_operation_plans_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 节日 / 大促 / 行业淡旺季日历（执行方案生成的生产变量）
CREATE TABLE IF NOT EXISTS calendar_events (
  id VARCHAR(64) PRIMARY KEY,
  event_code VARCHAR(64) NOT NULL,
  event_name VARCHAR(128) NOT NULL,
  event_type VARCHAR(32) NOT NULL COMMENT 'festival|jd_promo|holiday|industry_season',
  start_date DATE NOT NULL,
  end_date DATE NOT NULL,
  intensity VARCHAR(16) NOT NULL DEFAULT '中' COMMENT '高|中|低',
  prep_days INT NOT NULL DEFAULT 0 COMMENT '提前蓄水天数',
  categories VARCHAR(255) NOT NULL DEFAULT '' COMMENT '适用类目，空=全类目',
  description VARCHAR(512) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uk_calendar_event_code (event_code),
  INDEX idx_calendar_events_date (start_date, end_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 执行方案效果回执（章级 / 动作级 / 指标级）
CREATE TABLE IF NOT EXISTS plan_feedbacks (
  id VARCHAR(64) PRIMARY KEY,
  plan_id VARCHAR(64) NOT NULL DEFAULT '',
  merchant_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  plan_type VARCHAR(16) NOT NULL DEFAULT '',
  period_key VARCHAR(64) NOT NULL DEFAULT '',
  due_at DATETIME NULL,
  submitted_at DATETIME NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'pending' COMMENT 'pending|submitted|skipped',
  chapters_json LONGTEXT NULL,
  metrics_json LONGTEXT NULL,
  action_results_json LONGTEXT NULL,
  qualitative_text TEXT NULL,
  attachments_json LONGTEXT NULL,
  result_plan_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_plan_feedbacks_user_shop (user_id, shop_id),
  INDEX idx_plan_feedbacks_plan (plan_id),
  INDEX idx_plan_feedbacks_status (status, due_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS analysis_report_cache (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  entry_code VARCHAR(64) NOT NULL,
  workflow_run_id VARCHAR(64) NOT NULL,
  report_markdown LONGTEXT,
  chart_payloads_json LONGTEXT,
  generated_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL,
  UNIQUE KEY uk_cache_entry_shop (entry_code, shop_id),
  INDEX idx_cache_merchant (merchant_id),
  INDEX idx_cache_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS shop_operational_daily (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  fact_date DATE NOT NULL,
  data_category VARCHAR(64) NOT NULL COMMENT 'transaction|product|traffic_core',
  metrics_json JSON NOT NULL COMMENT '全部原始指标(含对比日列)',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_shop_op_daily (merchant_id, shop_id, fact_date, data_category),
  INDEX idx_shop_op_daily_shop_date (shop_id, fact_date),
  INDEX idx_shop_op_daily_category (data_category),
  INDEX idx_shop_op_daily_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS channel_operational_daily (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  fact_date DATE NOT NULL,
  channel_l1 VARCHAR(64) NOT NULL COMMENT '一级渠道: 站内场域|站外渠道',
  metrics_json JSON NOT NULL COMMENT '全部原始指标(含对比日列)',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_channel_op_daily (merchant_id, shop_id, fact_date, channel_l1),
  INDEX idx_channel_op_daily_shop_date (shop_id, fact_date),
  INDEX idx_channel_op_daily_channel (channel_l1),
  INDEX idx_channel_op_daily_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS channel_operational_summary (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  date_range VARCHAR(64) NOT NULL COMMENT '时间范围如2026-05-28~2026-06-26',
  channel VARCHAR(64) NOT NULL COMMENT '来源渠道: 搜索|频道|推荐等',
  metrics_json JSON NOT NULL COMMENT '全部原始指标(含对比日列)',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_channel_op_summary (merchant_id, shop_id, date_range, channel),
  INDEX idx_channel_op_summary_shop (shop_id),
  INDEX idx_channel_op_summary_channel (channel),
  INDEX idx_channel_op_summary_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS product_spu_snapshot (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  spu_id VARCHAR(64) NOT NULL COMMENT '商品编码',
  snapshot_date DATE NOT NULL COMMENT '快照日期',
  product_name TEXT NOT NULL,
  item_no VARCHAR(128) NOT NULL DEFAULT '' COMMENT '货号',
  category_l1 VARCHAR(128) NOT NULL DEFAULT '',
  category_l2 VARCHAR(128) NOT NULL DEFAULT '',
  category_l3 VARCHAR(128) NOT NULL DEFAULT '',
  category_l4 VARCHAR(128) NOT NULL DEFAULT '',
  brand VARCHAR(128) NOT NULL DEFAULT '',
  jd_price VARCHAR(64) NOT NULL DEFAULT '',
  total_stock VARCHAR(64) NOT NULL DEFAULT '',
  product_status VARCHAR(32) NOT NULL DEFAULT '',
  raw_data_json JSON NULL COMMENT '完整原始行',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_spu_snapshot (merchant_id, shop_id, spu_id, snapshot_date),
  INDEX idx_spu_snapshot_shop (shop_id),
  INDEX idx_spu_snapshot_spu (spu_id),
  INDEX idx_spu_snapshot_date (snapshot_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS product_sku_snapshot (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  sku_id VARCHAR(64) NOT NULL COMMENT 'SKUID',
  spu_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '商品编码',
  snapshot_date DATE NOT NULL COMMENT '快照日期',
  product_name TEXT NOT NULL,
  merchant_sku VARCHAR(128) NOT NULL DEFAULT '' COMMENT '商家SKU',
  sales_attribute TEXT NOT NULL COMMENT '销售属性',
  item_no VARCHAR(128) NOT NULL DEFAULT '' COMMENT '货号',
  category_l1 VARCHAR(128) NOT NULL DEFAULT '',
  category_l2 VARCHAR(128) NOT NULL DEFAULT '',
  category_l3 VARCHAR(128) NOT NULL DEFAULT '',
  category_l4 VARCHAR(128) NOT NULL DEFAULT '' COMMENT '末级类目',
  shop_category VARCHAR(128) NOT NULL DEFAULT '' COMMENT '店内分类',
  brand VARCHAR(128) NOT NULL DEFAULT '',
  jd_price VARCHAR(64) NOT NULL DEFAULT '',
  total_stock VARCHAR(64) NOT NULL DEFAULT '',
  available_stock VARCHAR(64) NOT NULL DEFAULT '',
  product_status VARCHAR(32) NOT NULL DEFAULT '',
  created_time VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'SKU创建时间',
  review_count VARCHAR(64) NOT NULL DEFAULT '' COMMENT '累计评价数',
  good_rate VARCHAR(64) NOT NULL DEFAULT '' COMMENT '好评度',
  product_link VARCHAR(512) NOT NULL DEFAULT '' COMMENT '商品链接',
  is_reservation VARCHAR(32) NOT NULL DEFAULT '' COMMENT '是否预订',
  short_title TEXT NOT NULL COMMENT '短标题',
  raw_data_json JSON NULL COMMENT '完整原始行',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_sku_snapshot (merchant_id, shop_id, sku_id, snapshot_date),
  INDEX idx_sku_snapshot_shop (shop_id),
  INDEX idx_sku_snapshot_sku (sku_id),
  INDEX idx_sku_snapshot_spu (spu_id),
  INDEX idx_sku_snapshot_date (snapshot_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS search_keyword_ranking (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  fact_date DATE NOT NULL,
  sku_id VARCHAR(64) NOT NULL COMMENT 'SKUID',
  product_name TEXT NOT NULL,
  keyword VARCHAR(255) NOT NULL COMMENT '搜索词',
  metrics_json JSON NOT NULL COMMENT '全部原始指标(含排名/曝光/点击/转化等)',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  job_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_search_kw_ranking (merchant_id, shop_id, fact_date, sku_id, keyword),
  INDEX idx_search_kw_ranking_shop_date (shop_id, fact_date),
  INDEX idx_search_kw_ranking_keyword (keyword),
  INDEX idx_search_kw_ranking_sku (sku_id),
  INDEX idx_search_kw_ranking_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS user_costs (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  cost_date DATE NOT NULL,
  cost_type VARCHAR(50) NOT NULL COMMENT '成本类型：广告费/推广费/物流费/人工费等',
  cost_category VARCHAR(100) NOT NULL DEFAULT '' COMMENT '成本分类',
  amount DECIMAL(12,2) NOT NULL COMMENT '金额',
  currency VARCHAR(10) NOT NULL DEFAULT 'CNY',
  description TEXT COMMENT '描述',
  source_file VARCHAR(255) NOT NULL DEFAULT '' COMMENT '来源文件名',
  analysis_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '关联的分析记录ID',
  raw_data JSON COMMENT '原始数据（DeepSeek提取的JSON）',
  created_at DATETIME NOT NULL,
  INDEX idx_user_costs_user_date (user_id, cost_date),
  INDEX idx_user_costs_merchant_date (merchant_id, cost_date),
  INDEX idx_user_costs_analysis_id (analysis_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS operation_data_backups (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  backup_name VARCHAR(255) NOT NULL DEFAULT '',
  table_counts JSON NOT NULL COMMENT '各表清空前的记录数',
  compressed_data LONGTEXT NOT NULL COMMENT 'gzip+base64压缩的备份数据',
  data_size BIGINT NOT NULL DEFAULT 0 COMMENT '压缩后字节数',
  status VARCHAR(32) NOT NULL DEFAULT 'active' COMMENT 'active|restored|deleted',
  created_at DATETIME NOT NULL,
  restored_at DATETIME NULL,
  INDEX idx_op_data_backups_merchant (merchant_id),
  INDEX idx_op_data_backups_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS keyword_analysis_summary (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  fact_date DATE NOT NULL,
  keyword VARCHAR(255) NOT NULL COMMENT '搜索词',
  sku_count INT NOT NULL DEFAULT 0 COMMENT '涉及SKU数',
  total_impressions INT NOT NULL DEFAULT 0 COMMENT '总曝光次数',
  total_clicks INT NOT NULL DEFAULT 0 COMMENT '总点击次数',
  total_orders INT NOT NULL DEFAULT 0 COMMENT '总成交单量',
  total_revenue DECIMAL(12,2) NOT NULL DEFAULT 0 COMMENT '总成交金额',
  total_items_sold INT NOT NULL DEFAULT 0 COMMENT '总成交商品件数',
  total_buyers INT NOT NULL DEFAULT 0 COMMENT '总成交用户数',
  avg_rank DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '平均排名',
  best_rank INT NOT NULL DEFAULT 0 COMMENT '最佳排名',
  worst_rank INT NOT NULL DEFAULT 0 COMMENT '最差排名',
  avg_click_rate DECIMAL(8,4) NOT NULL DEFAULT 0 COMMENT '平均点击率',
  avg_conversion_rate DECIMAL(8,4) NOT NULL DEFAULT 0 COMMENT '平均搜索转化率',
  avg_order_value DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '平均客单价',
  search_volume_range VARCHAR(64) NOT NULL DEFAULT '' COMMENT '搜索人数范围',
  keyword_tier VARCHAR(32) NOT NULL DEFAULT '' COMMENT 'core|high_exposure_low_conv|low_exposure_high_conv|long_tail|no_traffic',
  top_sku_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '表现最佳SKU',
  top_sku_revenue DECIMAL(12,2) NOT NULL DEFAULT 0 COMMENT '最佳SKU成交额',
  price_range_min DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT 'SKU最低价',
  price_range_max DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT 'SKU最高价',
  brands TEXT NOT NULL COMMENT '关联品牌(逗号分隔)',
  categories TEXT NOT NULL COMMENT '关联类目(逗号分隔)',
  metrics_json JSON NOT NULL COMMENT '完整汇总指标(含各SKU明细)',
  created_at DATETIME NOT NULL,
  UNIQUE KEY uniq_kw_summary (merchant_id, shop_id, fact_date, keyword),
  INDEX idx_kw_summary_keyword (keyword),
  INDEX idx_kw_summary_date (fact_date),
  INDEX idx_kw_summary_tier (keyword_tier),
  INDEX idx_kw_summary_shop_date (shop_id, fact_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_flexible_facts (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL,
  data_subject VARCHAR(128) NOT NULL DEFAULT '' COMMENT 'AI识别的数据主题，如"广告投放效果"',
  fact_date DATE NULL COMMENT 'AI识别的数据日期(可空)',
  time_granularity VARCHAR(32) NOT NULL DEFAULT '' COMMENT 'day|week|month|none',
  dimensions_json JSON NOT NULL COMMENT 'AI提取的灵活维度键值对',
  metrics_json JSON NOT NULL COMMENT 'AI提取的灵活指标键值对',
  summary_text TEXT COMMENT 'AI对该批数据的简要说明',
  source_file_name VARCHAR(255) NOT NULL DEFAULT '',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  INDEX idx_mff_merchant_shop (merchant_id, shop_id),
  INDEX idx_mff_subject (data_subject),
  INDEX idx_mff_fact_date (fact_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_page_layouts (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  user_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  page_key VARCHAR(64) NOT NULL DEFAULT '' COMMENT '页面标识，如dashboard',
  layout_json JSON NOT NULL COMMENT '区块布局blocks[]+数据绑定bindings',
  style_json JSON NOT NULL COMMENT '个性化样式配置',
  version INT NOT NULL DEFAULT 1,
  status VARCHAR(16) NOT NULL DEFAULT 'active' COMMENT 'active|draft',
  generated_by VARCHAR(16) NOT NULL DEFAULT 'rule' COMMENT 'ai|rule|manual',
  generated_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_mpl_user_page (user_id, page_key, status),
  INDEX idx_mpl_merchant (merchant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_image_tasks (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  merchant_id     VARCHAR(64) NOT NULL,
  shop_id         VARCHAR(64) NOT NULL DEFAULT '',
  task_id         VARCHAR(128) NOT NULL UNIQUE,
  task_type       VARCHAR(32) NOT NULL,
  status          VARCHAR(32) NOT NULL DEFAULT 'PENDING',
  model_key       VARCHAR(64) NOT NULL DEFAULT '',
  channel_mode    VARCHAR(32) NOT NULL DEFAULT '',
  aspect_ratio    VARCHAR(16) NOT NULL DEFAULT '',
  quality         VARCHAR(16) NOT NULL DEFAULT '',
  language        VARCHAR(16) NOT NULL DEFAULT '',
  generate_count  INT NOT NULL DEFAULT 0,
  reference_urls  JSON,
  params_json     JSON,
  result_json     JSON,
  points_cost     INT NOT NULL DEFAULT 0,
  error_msg       TEXT,
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_aiimg_merchant (merchant_id),
  INDEX idx_aiimg_status (status),
  INDEX idx_aiimg_type (task_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_image_usage (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  merchant_id     VARCHAR(64) NOT NULL,
  shop_id         VARCHAR(64) NOT NULL DEFAULT '',
  task_id         VARCHAR(128) NOT NULL,
  task_type       VARCHAR(32) NOT NULL,
  usage_type      VARCHAR(16) NOT NULL DEFAULT 'create',
  requested_count INT NOT NULL DEFAULT 0,
  completed_count INT NOT NULL DEFAULT 0,
  points_cost     INT NOT NULL DEFAULT 0,
  status          VARCHAR(16) NOT NULL DEFAULT 'PENDING',
  model_key       VARCHAR(64) NOT NULL DEFAULT '',
  created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  completed_at    DATETIME NULL,
  INDEX idx_aiusage_merchant (merchant_id),
  INDEX idx_aiusage_task (task_id),
  INDEX idx_aiusage_merchant_month (merchant_id, created_at),
  INDEX idx_aiusage_type (task_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_image_usage_monthly (
  id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  merchant_id     VARCHAR(64) NOT NULL,
  month           VARCHAR(7) NOT NULL,
  task_type       VARCHAR(32) NOT NULL,
  total_tasks     INT NOT NULL DEFAULT 0,
  total_requested INT NOT NULL DEFAULT 0,
  total_completed INT NOT NULL DEFAULT 0,
  total_points    INT NOT NULL DEFAULT 0,
  updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uniq_aiusage_monthly (merchant_id, month, task_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_market_index (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL DEFAULT '',
  industry_code VARCHAR(64) NOT NULL DEFAULT '',
  index_date DATE NOT NULL,
  overall_index DECIMAL(5,2) NOT NULL,
  fresh_aquatic_index DECIMAL(5,2) NOT NULL,
  hairy_crab_index DECIMAL(5,2) NOT NULL,
  gift_voucher_index DECIMAL(5,2) NOT NULL,
  gift_package_index DECIMAL(5,2) NOT NULL,
  is_predicted TINYINT(1) NOT NULL DEFAULT 0,
  trend_direction VARCHAR(16) NOT NULL DEFAULT 'stable',
  change_rate DECIMAL(5,2) NOT NULL DEFAULT 0,
  key_factors TEXT,
  analysis_summary TEXT,
  total_gmv DECIMAL(12,2) NULL,
  order_count DECIMAL(10,2) NULL,
  avg_price DECIMAL(8,2) NULL,
  active_merchants INT NULL,
  conversion_rate DECIMAL(5,2) NULL,
  hot_category VARCHAR(32) NULL,
  generated_at DATETIME NOT NULL,
  UNIQUE KEY uk_user_industry_date (user_id, industry_code, index_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS industry_market_settings (
  id VARCHAR(64) PRIMARY KEY,
  setting_key VARCHAR(128) NOT NULL UNIQUE,
  setting_value LONGTEXT NOT NULL,
  setting_group VARCHAR(64) NOT NULL DEFAULT 'general',
  description VARCHAR(255) NOT NULL DEFAULT '',
  updated_at DATETIME NOT NULL,
  INDEX idx_industry_market_settings_group (setting_group)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 产品文本方案（product-copy，复刻自行业数据后端，按用户隔离）
CREATE TABLE IF NOT EXISTS industry_product_copies (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  plan_date DATE NOT NULL,
  content_json LONGTEXT NOT NULL,
  created_at DATETIME NOT NULL,
  INDEX idx_product_copy_user (user_id),
  INDEX idx_product_copy_date (plan_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 产品文本方案用户配置（每用户一条，UPSERT）
CREATE TABLE IF NOT EXISTS industry_product_copy_configs (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL UNIQUE,
  brand_name VARCHAR(128) NOT NULL DEFAULT '',
  features JSON,
  sku_count INT NOT NULL DEFAULT 5,
  marketing_direction VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_product_copy_config_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 商户每日原始数据（无限容错）：整包 JSON 原样存储，零校验零格式限制，
-- 以 (merchant_id, shop_id, fact_date, source_type) 为唯一键按日 UPSERT，本日多次上传以最后一次为准
CREATE TABLE IF NOT EXISTS merchant_daily_data (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  fact_date DATE NOT NULL,
  source_type VARCHAR(64) NOT NULL DEFAULT 'daily',
  raw_json LONGTEXT NOT NULL COMMENT '整包原始数据 JSON，原样存储不解析',
  summary_json LONGTEXT NULL COMMENT 'AI 汇总分析结果 JSON（DeepSeek 分析总结产出）',
  source_ref VARCHAR(255) NOT NULL DEFAULT '',
  uploaded_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uniq_mdd_key (merchant_id, shop_id, fact_date, source_type),
  INDEX idx_mdd_merchant_date (merchant_id, fact_date),
  INDEX idx_mdd_shop_date (shop_id, fact_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS merchant_upload_keys (
  id VARCHAR(64) PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  upload_key_hash VARCHAR(96) NOT NULL,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  last_used_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uk_muk_merchant (merchant_id),
  INDEX idx_muk_hash (upload_key_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS collector_servers (
  server_id VARCHAR(64) PRIMARY KEY,
  base_url VARCHAR(255) NOT NULL DEFAULT '',
  collector_token VARCHAR(96) NOT NULL DEFAULT '',
  accounts_json MEDIUMTEXT NOT NULL,
  server_api_key_hash VARCHAR(96) NOT NULL DEFAULT '',
  provision_token_hash VARCHAR(96) NOT NULL DEFAULT '',
  provision_token_expires_at DATETIME NULL,
  config_version INT NOT NULL DEFAULT 1,
  last_heartbeat DATETIME NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'registering',
  remark VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  INDEX idx_cs_status (status),
  INDEX idx_cs_prov_hash (provision_token_hash),
  INDEX idx_cs_api_hash (server_api_key_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS invite_codes (
  id VARCHAR(64) PRIMARY KEY,
  token VARCHAR(64) NOT NULL UNIQUE,
  created_by VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  used_by VARCHAR(64) NOT NULL DEFAULT '',
  remark VARCHAR(255) NOT NULL DEFAULT '',
  expires_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  used_at DATETIME NULL,
  INDEX idx_invite_codes_status (status),
  INDEX idx_invite_codes_created_by (created_by)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS legal_documents (
  id VARCHAR(64) PRIMARY KEY,
  code VARCHAR(64) NOT NULL UNIQUE,
  title VARCHAR(128) NOT NULL,
  content LONGTEXT NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'published',
  version VARCHAR(32) NOT NULL DEFAULT 'v1',
  updated_at DATETIME NOT NULL,
  INDEX idx_legal_documents_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 用户协议签署留证（数据共享协议书等）：用户扫码登录后确认绑定数据源时签署，
-- 记录协议版本与内容指纹 + 被授权采样的京东店铺身份，作为采集授权凭据。
CREATE TABLE IF NOT EXISTS user_agreement_signatures (
  id VARCHAR(64) PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL,
  merchant_id VARCHAR(64) NOT NULL,
  doc_code VARCHAR(64) NOT NULL,
  doc_version VARCHAR(32) NOT NULL,
  content_hash VARCHAR(64) NOT NULL DEFAULT '',
  shop_merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  shop_name VARCHAR(255) NOT NULL DEFAULT '',
  jd_category_level1 VARCHAR(100) NOT NULL DEFAULT '',
  jd_category_level2 VARCHAR(100) NOT NULL DEFAULT '',
  jd_category_level3 VARCHAR(100) NOT NULL DEFAULT '',
  ip_address VARCHAR(64) NOT NULL DEFAULT '',
  user_agent VARCHAR(255) NOT NULL DEFAULT '',
  signed_at DATETIME NOT NULL,
  INDEX idx_user_agreement_sign_user (user_id, doc_code),
  INDEX idx_user_agreement_sign_shop (shop_merchant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
`

	if _, err := db.Exec(schema); err != nil {
		return err
	}

	// 采集流程编辑器·总结入库表（2026-10-10 客户端五阶段流水线第 5 阶段入库）
	if err := ensureFlowSummarySchema(db); err != nil {
		return err
	}

	// 邀请注册·法律文件种子：首次创建时写入占位「注册协议」「免责声明」，管理员可在管理后台编辑
	if err := seedLegalDocuments(db); err != nil {
		return err
	}

	// 老库迁移：merchant_daily_data 补 AI 汇总结果列（2026-08-23 Excel 解析上传→AI 总结入库）
	if err := addColumnIfMissing(db, "merchant_daily_data", "summary_json", "ALTER TABLE merchant_daily_data ADD COLUMN summary_json LONGTEXT NULL COMMENT 'AI 汇总分析结果 JSON（DeepSeek 分析总结产出）' AFTER raw_json"); err != nil {
		return err
	}

	// 老库迁移：user_agreement_signatures 补三级类目列（2026-09-24 绑定向导支持三级类目选择，
	// 协议留证按京东级联原样记录一级/二级/三级；三级留空记空串）
	if err := addColumnIfMissing(db, "user_agreement_signatures", "jd_category_level3", "ALTER TABLE user_agreement_signatures ADD COLUMN jd_category_level3 VARCHAR(100) NOT NULL DEFAULT '' AFTER jd_category_level2"); err != nil {
		return err
	}

	// 采集脚本（collect_scripts）：客户端采集流程由管理后台动态编排（草稿→发布），客户端读取已发布脚本按顺序执行
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_scripts (
  id VARCHAR(64) PRIMARY KEY,
  script_code VARCHAR(64) NOT NULL,
  script_name VARCHAR(128) NOT NULL,
  description VARCHAR(512) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'draft' COMMENT 'draft 草稿 / published 已发布（客户端仅执行 published）',
  steps_json LONGTEXT NOT NULL COMMENT '有序步骤数组 JSON：{steps:[{seq,action,name,args,outputKey,retryCount,onError}]}',
  version_no INT NOT NULL DEFAULT 1,
  created_by VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  published_at DATETIME NULL,
  UNIQUE KEY uniq_cs_code (script_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`); err != nil {
		return err
	}

	// 采集执行记录（collect_script_runs）：客户端逐步骤执行时实时上报步骤状态与结果
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_script_runs (
  id VARCHAR(64) PRIMARY KEY,
  script_id VARCHAR(64) NOT NULL,
  script_code VARCHAR(64) NOT NULL,
  script_version INT NOT NULL DEFAULT 1,
  merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'running' COMMENT 'running 执行中 / success 成功 / failed 失败',
  steps_result_json LONGTEXT NULL COMMENT '步骤结果数组 JSON：[{seq,action,name,status,output?,error?,latencyMs}]',
  error_message VARCHAR(1024) NOT NULL DEFAULT '',
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  updated_at DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`); err != nil {
		return err
	}

	// 采集流程组（collect_flow_groups）：管理员仅维护「需识别的页面 URL 列表」，客户端访问各页提取昨日数据。
	// 已取代 collect_scripts 的步骤(scripts)编排方式。
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_flow_groups (
  id VARCHAR(64) PRIMARY KEY,
  flow_code VARCHAR(64) NOT NULL,
  flow_name VARCHAR(128) NOT NULL,
  description VARCHAR(512) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT 'draft' COMMENT 'draft 草稿 / published 已发布（客户端仅执行 published）',
  pages_json LONGTEXT NOT NULL COMMENT '页面 URL 列表 JSON：{pages:[{seq,url,pageType,sourceType}]}',
  version_no INT NOT NULL DEFAULT 1,
  created_by VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  published_at DATETIME NULL,
  UNIQUE KEY uniq_cfg_code (flow_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`); err != nil {
		return err
	}

	// 采集流程组执行记录（collect_flow_runs）：客户端逐页采集时实时上报每页结果，汇总后写最终店铺日报（store 于 merchant_daily_data source_type=flow_daily）
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_flow_runs (
  id VARCHAR(64) PRIMARY KEY,
  flow_id VARCHAR(64) NOT NULL,
  flow_code VARCHAR(64) NOT NULL,
  flow_version INT NOT NULL DEFAULT 1,
  merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  fact_date VARCHAR(16) NOT NULL DEFAULT '' COMMENT '数据日期（昨日 YYYY-MM-DD）',
  status VARCHAR(16) NOT NULL DEFAULT 'running' COMMENT 'running 执行中 / success 成功 / failed 失败',
  pages_result_json LONGTEXT NULL COMMENT '页面结果数组 JSON：[{seq,url,pageType,status,output?,error?}]',
  summary_json LONGTEXT NULL COMMENT '最终店铺日报总体分析结果 JSON（ocr-summary 返回）',
  error_message VARCHAR(1024) NOT NULL DEFAULT '',
  started_at DATETIME NOT NULL,
  finished_at DATETIME NULL,
  updated_at DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`); err != nil {
		return err
	}

	// 客户端（Windows 桌面端）状态与日志同步
	// - client_last_seen_at / client_version / client_platform：客户端最近一次心跳，供 web 前端判断「是否登录过客户端」
	// - client_sync_logs：客户端采集/上传日志同步，供用户与管理员排查
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS client_sync_logs (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '用户（商户）ID',
  merchant_id VARCHAR(64) NOT NULL DEFAULT '',
  channel VARCHAR(32) NOT NULL DEFAULT 'collect' COMMENT '采集/上传/系统 等',
  level VARCHAR(16) NOT NULL DEFAULT 'info',
  message TEXT NOT NULL,
  run_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '采集流程 runId，便于关联执行记录',
  client_version VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  INDEX idx_client_sync_logs_user_time (user_id, created_at),
  INDEX idx_client_sync_logs_level (level),
  INDEX idx_client_sync_logs_channel (channel)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`); err != nil {
		return err
	}

	clientStatusColumns := map[string]string{
		"client_last_seen_at": "ALTER TABLE merchant_users ADD COLUMN client_last_seen_at DATETIME NULL AFTER status",
		"client_version":      "ALTER TABLE merchant_users ADD COLUMN client_version VARCHAR(64) NOT NULL DEFAULT '' AFTER client_last_seen_at",
		"client_platform":     "ALTER TABLE merchant_users ADD COLUMN client_platform VARCHAR(32) NOT NULL DEFAULT '' AFTER client_version",
	}
	for column, ddl := range clientStatusColumns {
		if err := addColumnIfMissing(db, "merchant_users", column, ddl); err != nil {
			return err
		}
	}

	// 商户品牌列表（管理后台设置，用户端产品文本方案页下拉选择；JSON 数组字符串）
	if err := addColumnIfMissing(db, "merchant_users", "brands",
		"ALTER TABLE merchant_users ADD COLUMN brands TEXT NULL COMMENT '商户品牌列表 JSON 数组（管理后台设置，用户端下拉选择）' AFTER client_platform"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "merchant_users", "competitor_brands",
		"ALTER TABLE merchant_users ADD COLUMN competitor_brands TEXT NULL COMMENT '竞品品牌列表 JSON 数组（0-20 个，用户/管理后台设置，用于竞品分析生成）' AFTER brands"); err != nil {
		return err
	}

	ticketColumns := map[string]string{
		"merchant_id":         "ALTER TABLE tickets ADD COLUMN merchant_id VARCHAR(64) NOT NULL DEFAULT '' AFTER ticket_no",
		"shop_id":             "ALTER TABLE tickets ADD COLUMN shop_id VARCHAR(64) NOT NULL DEFAULT '' AFTER merchant_id",
		"creator_name":        "ALTER TABLE tickets ADD COLUMN creator_name VARCHAR(64) NOT NULL DEFAULT '' AFTER merchant_name",
		"creator_user_id":     "ALTER TABLE tickets ADD COLUMN creator_user_id VARCHAR(64) NOT NULL DEFAULT '' AFTER creator_name",
		"ticket_type":         "ALTER TABLE tickets ADD COLUMN ticket_type VARCHAR(64) NOT NULL DEFAULT '' AFTER creator_name",
		"contact_phone":       "ALTER TABLE tickets ADD COLUMN contact_phone VARCHAR(32) NOT NULL DEFAULT '' AFTER description",
		"source_client":       "ALTER TABLE tickets ADD COLUMN source_client VARCHAR(32) NOT NULL DEFAULT '' AFTER contact_phone",
		"is_business_blocked": "ALTER TABLE tickets ADD COLUMN is_business_blocked TINYINT(1) NOT NULL DEFAULT 0 AFTER source_client",
		"reopen_count":        "ALTER TABLE tickets ADD COLUMN reopen_count INT NOT NULL DEFAULT 0 AFTER is_business_blocked",
		"urge_count":          "ALTER TABLE tickets ADD COLUMN urge_count INT NOT NULL DEFAULT 0 AFTER reopen_count",
	}
	for column, ddl := range ticketColumns {
		if err := addColumnIfMissing(db, "tickets", column, ddl); err != nil {
			return err
		}
	}
	if err := addColumnIfMissing(db, "ticket_messages", "attachments_json", "ALTER TABLE ticket_messages ADD COLUMN attachments_json JSON NOT NULL AFTER content"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "workflow_code", "ALTER TABLE workflows ADD COLUMN workflow_code VARCHAR(64) NOT NULL DEFAULT '' AFTER id"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "biz_module", "ALTER TABLE workflows ADD COLUMN biz_module VARCHAR(64) NOT NULL DEFAULT '' AFTER workflow_code"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "request_type", "ALTER TABLE workflows ADD COLUMN request_type VARCHAR(64) NOT NULL DEFAULT '' AFTER biz_module"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "match_priority", "ALTER TABLE workflows ADD COLUMN match_priority INT NOT NULL DEFAULT 100 AFTER status"); err != nil {
		return err
	}
	// 执行方案版本化与回执闭环（2026-10-21）：老库 operation_plans 仅有骨架字段，
	// 版本链 / 来源分析 / 回执要求等列由下列迁移补齐（新库建表已直接包含）。
	for _, column := range []struct {
		name string
		ddl  string
	}{
		{"period_key", "ALTER TABLE operation_plans ADD COLUMN period_key VARCHAR(64) NOT NULL DEFAULT '' AFTER plan_type"},
		{"version", "ALTER TABLE operation_plans ADD COLUMN version INT NOT NULL DEFAULT 1 AFTER period_key"},
		{"root_plan_id", "ALTER TABLE operation_plans ADD COLUMN root_plan_id VARCHAR(64) NOT NULL DEFAULT '' AFTER version"},
		{"supersedes_plan_id", "ALTER TABLE operation_plans ADD COLUMN supersedes_plan_id VARCHAR(64) NOT NULL DEFAULT '' AFTER root_plan_id"},
		{"parent_plan_id", "ALTER TABLE operation_plans ADD COLUMN parent_plan_id VARCHAR(64) NOT NULL DEFAULT '' AFTER supersedes_plan_id"},
		{"plan_summary", "ALTER TABLE operation_plans ADD COLUMN plan_summary TEXT NULL AFTER parent_plan_id"},
		{"goals_json", "ALTER TABLE operation_plans ADD COLUMN goals_json LONGTEXT NULL AFTER plan_summary"},
		{"resources_json", "ALTER TABLE operation_plans ADD COLUMN resources_json LONGTEXT NULL AFTER goals_json"},
		{"plan_risks_json", "ALTER TABLE operation_plans ADD COLUMN plan_risks_json LONGTEXT NULL AFTER resources_json"},
		{"receipt_requirements_json", "ALTER TABLE operation_plans ADD COLUMN receipt_requirements_json LONGTEXT NULL AFTER plan_risks_json"},
		{"source_analysis_json", "ALTER TABLE operation_plans ADD COLUMN source_analysis_json LONGTEXT NULL AFTER receipt_requirements_json"},
		{"adjustment_note", "ALTER TABLE operation_plans ADD COLUMN adjustment_note TEXT NULL AFTER source_analysis_json"},
	} {
		if err := addColumnIfMissing(db, "operation_plans", column.name, column.ddl); err != nil {
			return err
		}
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "run_title", "ALTER TABLE workflow_test_runs ADD COLUMN run_title VARCHAR(128) NOT NULL DEFAULT '' AFTER workflow_version_id"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "input_type", "ALTER TABLE workflow_test_runs ADD COLUMN input_type VARCHAR(32) NOT NULL DEFAULT 'text' AFTER test_type"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "ocr_enabled", "ALTER TABLE workflow_test_runs ADD COLUMN ocr_enabled TINYINT(1) NOT NULL DEFAULT 0 AFTER input_type"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "ocr_engine_type", "ALTER TABLE workflow_test_runs ADD COLUMN ocr_engine_type VARCHAR(32) NOT NULL DEFAULT '' AFTER ocr_enabled"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "asset_ids_json", "ALTER TABLE workflow_test_runs ADD COLUMN asset_ids_json JSON NOT NULL AFTER summary"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "raw_block_count", "ALTER TABLE workflow_test_runs ADD COLUMN raw_block_count INT NOT NULL DEFAULT 0 AFTER asset_ids_json"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "recognized_item_count", "ALTER TABLE workflow_test_runs ADD COLUMN recognized_item_count INT NOT NULL DEFAULT 0 AFTER raw_block_count"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "evaluation_status", "ALTER TABLE workflow_test_runs ADD COLUMN evaluation_status VARCHAR(32) NOT NULL DEFAULT '' AFTER recognized_item_count"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "evaluation_comment", "ALTER TABLE workflow_test_runs ADD COLUMN evaluation_comment TEXT NOT NULL AFTER evaluation_status"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "operator_user_id", "ALTER TABLE workflow_test_runs ADD COLUMN operator_user_id VARCHAR(64) NOT NULL DEFAULT '' AFTER evaluation_comment"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "workflow_run_id", "ALTER TABLE workflow_test_runs ADD COLUMN workflow_run_id VARCHAR(64) NOT NULL DEFAULT '' AFTER evaluation_comment"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "expected_text", "ALTER TABLE workflow_test_runs ADD COLUMN expected_text TEXT NULL AFTER workflow_run_id"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "actual_text", "ALTER TABLE workflow_test_runs ADD COLUMN actual_text LONGTEXT NULL AFTER expected_text"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "assertion_status", "ALTER TABLE workflow_test_runs ADD COLUMN assertion_status VARCHAR(32) NOT NULL DEFAULT '' AFTER actual_text"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "assertion_summary", "ALTER TABLE workflow_test_runs ADD COLUMN assertion_summary TEXT NULL AFTER assertion_status"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "updated_at", "ALTER TABLE workflow_test_runs ADD COLUMN updated_at DATETIME NOT NULL AFTER operator_name"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_test_runs", "finished_at", "ALTER TABLE workflow_test_runs ADD COLUMN finished_at DATETIME NULL AFTER updated_at"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "business_entries", "route_path", "ALTER TABLE business_entries ADD COLUMN route_path VARCHAR(64) NOT NULL DEFAULT '' AFTER entry_code"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_runs", "business_entry_id", "ALTER TABLE workflow_runs ADD COLUMN business_entry_id VARCHAR(64) NOT NULL DEFAULT '' AFTER request_id"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_runs", "business_entry_code", "ALTER TABLE workflow_runs ADD COLUMN business_entry_code VARCHAR(64) NOT NULL DEFAULT '' AFTER business_entry_id"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflow_node_runs", "step_no", "ALTER TABLE workflow_node_runs ADD COLUMN step_no INT NOT NULL DEFAULT 0 AFTER workflow_run_id"); err != nil {
		return err
	}
	adminSessionColumns := map[string]string{
		"refresh_token":      "ALTER TABLE admin_sessions ADD COLUMN refresh_token VARCHAR(128) NOT NULL DEFAULT '' AFTER token",
		"refresh_expires_at": "ALTER TABLE admin_sessions ADD COLUMN refresh_expires_at DATETIME NOT NULL DEFAULT '1970-01-01 00:00:00' AFTER expires_at",
		"revoked_at":         "ALTER TABLE admin_sessions ADD COLUMN revoked_at DATETIME NULL AFTER refresh_expires_at",
	}
	for column, ddl := range adminSessionColumns {
		if err := addColumnIfMissing(db, "admin_sessions", column, ddl); err != nil {
			return err
		}
	}
	merchantSessionColumns := map[string]string{
		"refresh_token":      "ALTER TABLE merchant_sessions ADD COLUMN refresh_token VARCHAR(128) NOT NULL DEFAULT '' AFTER token",
		"refresh_expires_at": "ALTER TABLE merchant_sessions ADD COLUMN refresh_expires_at DATETIME NOT NULL DEFAULT '1970-01-01 00:00:00' AFTER expires_at",
		"revoked_at":         "ALTER TABLE merchant_sessions ADD COLUMN revoked_at DATETIME NULL AFTER refresh_expires_at",
		// client 端标识（web / miniprogram）：仅用于审计与按端吊销，不参与权限判断
		"client": "ALTER TABLE merchant_sessions ADD COLUMN client VARCHAR(32) NOT NULL DEFAULT 'web' AFTER user_id",
	}
	for column, ddl := range merchantSessionColumns {
		if err := addColumnIfMissing(db, "merchant_sessions", column, ddl); err != nil {
			return err
		}
	}
	merchantUserColumns := map[string]string{
		"merchant_no":        "ALTER TABLE merchant_users ADD COLUMN merchant_no VARCHAR(64) NOT NULL DEFAULT '' AFTER merchant_name",
		"merchant_status":    "ALTER TABLE merchant_users ADD COLUMN merchant_status VARCHAR(32) NOT NULL DEFAULT 'active' AFTER merchant_no",
		"contact_name":       "ALTER TABLE merchant_users ADD COLUMN contact_name VARCHAR(64) NOT NULL DEFAULT '' AFTER merchant_status",
		"contact_phone":      "ALTER TABLE merchant_users ADD COLUMN contact_phone VARCHAR(32) NOT NULL DEFAULT '' AFTER contact_name",
		"primary_shop_id":    "ALTER TABLE merchant_users ADD COLUMN primary_shop_id VARCHAR(64) NOT NULL DEFAULT '' AFTER contact_phone",
		"primary_shop_name":  "ALTER TABLE merchant_users ADD COLUMN primary_shop_name VARCHAR(128) NOT NULL DEFAULT '' AFTER primary_shop_id",
		"has_all_categories": "ALTER TABLE merchant_users ADD COLUMN has_all_categories TINYINT(1) NOT NULL DEFAULT 0 AFTER role_code",
	}
	for column, ddl := range merchantUserColumns {
		if err := addColumnIfMissing(db, "merchant_users", column, ddl); err != nil {
			return err
		}
	}
	// 新增 wechat / region / address 列（用户资料扩展）
	profileColumns := map[string]string{
		"wechat":  "ALTER TABLE merchant_users ADD COLUMN wechat VARCHAR(255) NOT NULL DEFAULT '' AFTER phone",
		"region":  "ALTER TABLE merchant_users ADD COLUMN region VARCHAR(255) NOT NULL DEFAULT '' AFTER wechat",
		"address": "ALTER TABLE merchant_users ADD COLUMN address VARCHAR(500) NOT NULL DEFAULT '' AFTER region",
	}
	for column, ddl := range profileColumns {
		if err := addColumnIfMissing(db, "merchant_users", column, ddl); err != nil {
			return err
		}
	}
	// 公司主体名称：采集服务从京麦「店铺信息」页提取后同步（仅店铺ID校验一致时写入）
	if err := addColumnIfMissing(db, "merchant_users", "company_name", "ALTER TABLE merchant_users ADD COLUMN company_name VARCHAR(128) NOT NULL DEFAULT '' AFTER primary_shop_name"); err != nil {
		return err
	}
	// 默认店铺名称确认标记：客户端确认京东店铺即本店铺后置 1，每个用户仅一次修改默认店铺的机会
	if err := addColumnIfMissing(db, "merchant_users", "default_shop_name_confirmed", "ALTER TABLE merchant_users ADD COLUMN default_shop_name_confirmed TINYINT(1) NOT NULL DEFAULT 0 AFTER company_name"); err != nil {
		return err
	}
	// 页面权限套餐绑定列：当前用户绑定的页面权限套餐 id（" 表示未绑定，走独立页面权限配置）
	if err := addColumnIfMissing(db, "merchant_users", "page_perm_plan_id", "ALTER TABLE merchant_users ADD COLUMN page_perm_plan_id VARCHAR(64) NOT NULL DEFAULT '' AFTER address"); err != nil {
		return err
	}
	// 使用到期时间：管理员设置的账号使用截止时间，空 = 永久
	if err := addColumnIfMissing(db, "merchant_users", "expires_at", "ALTER TABLE merchant_users ADD COLUMN expires_at DATETIME NULL DEFAULT NULL AFTER page_perm_plan_id"); err != nil {
		return err
	}
	// 每日自动采集（2026-09）：开关 / 管理员偏好时刻 / 系统分配时刻 / 最近成功采集日期
	autoCollectColumns := map[string]string{
		"collect_auto_enabled":     "ALTER TABLE merchant_users ADD COLUMN collect_auto_enabled TINYINT(1) NOT NULL DEFAULT 0 AFTER expires_at",
		"collect_auto_pref_time":   "ALTER TABLE merchant_users ADD COLUMN collect_auto_pref_time VARCHAR(8) NOT NULL DEFAULT '' AFTER collect_auto_enabled",
		"collect_auto_assign_time": "ALTER TABLE merchant_users ADD COLUMN collect_auto_assign_time VARCHAR(8) NOT NULL DEFAULT '' AFTER collect_auto_pref_time",
		"collect_last_date":        "ALTER TABLE merchant_users ADD COLUMN collect_last_date DATE NULL DEFAULT NULL AFTER collect_auto_assign_time",
		// 无限次采集开关（2026-09-20）：管理后台按用户开启后，手动采集不再受每日次数上限约束
		"unlimited_collect": "ALTER TABLE merchant_users ADD COLUMN unlimited_collect TINYINT(1) NOT NULL DEFAULT 0 AFTER collect_last_date",
		// 每日采集次数上限（2026-11-04）：管理后台按用户设置；0 = 不限；unlimited_collect=1 时视为不限
		"daily_collect_limit": "ALTER TABLE merchant_users ADD COLUMN daily_collect_limit INT NOT NULL DEFAULT 0 AFTER unlimited_collect",
		// 无限次分析开关（2026-11-05）：置 1 后「一键生成全部」不再受每日次数限制
		"unlimited_analysis": "ALTER TABLE merchant_users ADD COLUMN unlimited_analysis TINYINT(1) NOT NULL DEFAULT 0 AFTER daily_collect_limit",
		// 每日分析次数上限（2026-11-05）：管理后台按用户设置；0 = 不限；unlimited_analysis=1 时视为不限；默认每日 1 次
		"daily_analysis_limit": "ALTER TABLE merchant_users ADD COLUMN daily_analysis_limit INT NOT NULL DEFAULT 1 AFTER unlimited_analysis",
	}
	for column, ddl := range autoCollectColumns {
		if err := addColumnIfMissing(db, "merchant_users", column, ddl); err != nil {
			return err
		}
	}
	// 加宽联系人字段为 TEXT 以容纳加密后的密文
	for _, col := range []string{"contact_name", "contact_phone", "email", "phone", "wechat"} {
		if err := upgradeColumnToTextType(db, "merchant_users", col); err != nil {
			return err
		}
	}
	// merchants 表的联系人字段也加宽为 TEXT（sync 会写入加密数据）
	for _, col := range []string{"contact_name", "contact_phone"} {
		if err := upgradeColumnToTextType(db, "merchants", col); err != nil {
			return err
		}
	}
	// 通知偏好表
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS merchant_user_settings (
		id VARCHAR(64) PRIMARY KEY,
		user_id VARCHAR(64) NOT NULL UNIQUE,
		settings JSON NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		INDEX idx_merchant_user_settings_user_id (user_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "merchant_tag_bindings", "user_id", "ALTER TABLE merchant_tag_bindings ADD COLUMN user_id VARCHAR(64) NOT NULL DEFAULT '' AFTER merchant_id"); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_workflows_workflow_code ON workflows (workflow_code)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_workflows_biz_module ON workflows (biz_module)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_workflows_request_type ON workflows (request_type)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_business_entries_code ON business_entries (entry_code)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_business_entries_route_path ON business_entries (route_path)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_business_entries_status ON business_entries (status)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_business_entries_sort_no ON business_entries (sort_no)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_workflow_runs_business_entry_id ON workflow_runs (business_entry_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_workflow_runs_business_entry_code ON workflow_runs (business_entry_code)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_tickets_merchant_id ON tickets (merchant_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_tickets_shop_id ON tickets (shop_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_tickets_creator_user_id ON tickets (creator_user_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_admin_sessions_refresh_token ON admin_sessions (refresh_token)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_merchant_sessions_refresh_token ON merchant_sessions (refresh_token)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	// 按端吊销（小程序解绑时作废该用户全部 miniprogram 会话）
	if _, err := db.Exec(`CREATE INDEX idx_merchant_sessions_user_client ON merchant_sessions (user_id, client)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_merchant_users_merchant_status ON merchant_users (merchant_status)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_merchant_users_primary_shop_id ON merchant_users (primary_shop_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_merchant_tag_bindings_user_id ON merchant_tag_bindings (user_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_admin_audit_logs_actor_user_id ON admin_audit_logs (actor_user_id)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_admin_audit_logs_action ON admin_audit_logs (action)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_admin_audit_logs_target_type ON admin_audit_logs (target_type)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_admin_audit_logs_created_at ON admin_audit_logs (created_at)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "default_model_name", "ALTER TABLE ai_provider_api_keys ADD COLUMN default_model_name VARCHAR(128) NOT NULL DEFAULT '' AFTER base_url"); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX idx_ai_provider_api_keys_model ON ai_provider_api_keys (provider_code, default_model_name)`); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "low_balance_threshold", "ALTER TABLE ai_provider_api_keys ADD COLUMN low_balance_threshold DECIMAL(18,6) NOT NULL DEFAULT 10 AFTER notes"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "last_balance_total", "ALTER TABLE ai_provider_api_keys ADD COLUMN last_balance_total DECIMAL(18,6) NOT NULL DEFAULT 0 AFTER low_balance_threshold"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "last_balance_currency", "ALTER TABLE ai_provider_api_keys ADD COLUMN last_balance_currency VARCHAR(16) NOT NULL DEFAULT '' AFTER last_balance_total"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "last_balance_status", "ALTER TABLE ai_provider_api_keys ADD COLUMN last_balance_status VARCHAR(32) NOT NULL DEFAULT '' AFTER last_balance_currency"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "last_balance_at", "ALTER TABLE ai_provider_api_keys ADD COLUMN last_balance_at DATETIME NULL AFTER last_balance_status"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "ai_provider_api_keys", "last_balance_error", "ALTER TABLE ai_provider_api_keys ADD COLUMN last_balance_error VARCHAR(255) NOT NULL DEFAULT '' AFTER last_balance_at"); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS ai_provider_api_key_balance_snapshots (
		id VARCHAR(64) PRIMARY KEY,
		key_id VARCHAR(64) NOT NULL,
		provider_code VARCHAR(64) NOT NULL,
		total_balance DECIMAL(18,6) NOT NULL DEFAULT 0,
		currency VARCHAR(16) NOT NULL DEFAULT '',
		success TINYINT(1) NOT NULL DEFAULT 0,
		status VARCHAR(32) NOT NULL DEFAULT '',
		error_message VARCHAR(255) NOT NULL DEFAULT '',
		latency_ms INT NOT NULL DEFAULT 0,
		source VARCHAR(32) NOT NULL DEFAULT 'manual',
		queried_at DATETIME NOT NULL,
		INDEX idx_api_key_balance_snapshots_key_id (key_id, queried_at),
		INDEX idx_api_key_balance_snapshots_queried_at (queried_at)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	if _, err := db.Exec(`ALTER TABLE ai_provider_api_key_balance_snapshots MODIFY COLUMN source VARCHAR(32) NOT NULL DEFAULT 'manual'`); err != nil && !strings.Contains(err.Error(), "doesn't exist") {
		return err
	}
	// workflow_test_ocr_blocks.text_content: TEXT → LONGTEXT
	// 一条原始块可能承载整份文件的结构化 JSON（Excel 多 sheet / 长文本），
	// 64KB 的 TEXT 在 utf8mb4 + 中文场景下会被「Data too long for column」挡掉；
	// 升到 LONGTEXT（4GB）一劳永逸，避免后续再撞容量。
	if err := upgradeColumnToLongText(db, "workflow_test_ocr_blocks", "text_content"); err != nil {
		return err
	}
	// workflows: 为每个工作流绑定 AI API Key
	// 业务诉求：管理后台的运营/Agent 技术部会把工作流委托给具体供应商账号，
	// 节点执行时必须强制走这一把 key，避免落入池轮换带来的额度/合规不确定性。
	if err := addColumnIfMissing(db, "workflow_test_ocr_blocks", "metadata_json", "ALTER TABLE workflow_test_ocr_blocks ADD COLUMN metadata_json JSON NULL AFTER bbox_json"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "apikey_id", "ALTER TABLE workflows ADD COLUMN apikey_id VARCHAR(64) NOT NULL DEFAULT '' AFTER match_priority"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "workflows", "provider_code", "ALTER TABLE workflows ADD COLUMN provider_code VARCHAR(64) NOT NULL DEFAULT '' AFTER apikey_id"); err != nil {
		return err
	}
	if err := addIndexIfMissing(db, "idx_workflows_apikey_id", "ALTER TABLE workflows ADD INDEX idx_workflows_apikey_id (apikey_id)"); err != nil && !strings.Contains(err.Error(), "Duplicate key name") {
		return err
	}

	// ===== 行业数据功能（十一大章节） =====
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS industry_catalog (
		id VARCHAR(64) PRIMARY KEY,
		industry_code VARCHAR(64) NOT NULL UNIQUE,
		industry_name VARCHAR(100) NOT NULL,
		industry_name_en VARCHAR(100) NOT NULL DEFAULT '',
		parent_code VARCHAR(64) NOT NULL DEFAULT '',
		sort_order INT NOT NULL DEFAULT 0,
		is_active TINYINT NOT NULL DEFAULT 1,
		description TEXT,
		created_at DATETIME NOT NULL,
		INDEX idx_industry_catalog_parent (parent_code),
		INDEX idx_industry_catalog_active_sort (is_active, sort_order)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_industry_bindings (
		id VARCHAR(64) PRIMARY KEY,
		user_id VARCHAR(64) NOT NULL UNIQUE,
		merchant_id VARCHAR(64) NOT NULL,
		industry_code VARCHAR(64) NOT NULL,
		industry_name VARCHAR(100) NOT NULL,
		sub_industry VARCHAR(100) NOT NULL DEFAULT '',
		bound_at DATETIME NOT NULL,
		INDEX idx_user_industry_binding_user (user_id),
		INDEX idx_user_industry_binding_industry (industry_code)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	// 细分行业列迁移（老库补列）
	if err := addColumnIfMissing(db, "user_industry_bindings", "sub_industry", "ALTER TABLE user_industry_bindings ADD COLUMN sub_industry VARCHAR(100) NOT NULL DEFAULT '' AFTER industry_name"); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS industry_daily_data (
		id VARCHAR(64) PRIMARY KEY,
		industry_code VARCHAR(64) NOT NULL,
		data_date DATE NOT NULL,
		metrics_json JSON,
		charts_json JSON,
		data_lists_json JSON,
		history_summary_text LONGTEXT,
		news_text LONGTEXT,
		advice_json JSON,
		product_analysis_json JSON,
		ad_plan_json JSON,
		user_persona_json JSON,
		competitor_analysis_json JSON,
		policy_compliance_json JSON,
		financial_analysis_json JSON,
		after_sales_service_json JSON,
		summary TEXT,
		trend_judgment TEXT,
		risk_warning_text LONGTEXT,
		generated_by_user_id VARCHAR(64) NOT NULL DEFAULT '',
		generated_by_merchant_id VARCHAR(64) NOT NULL DEFAULT '',
		model_name VARCHAR(100) NOT NULL DEFAULT '',
		model_preset VARCHAR(50) NOT NULL DEFAULT '',
		prompt_tokens INT NOT NULL DEFAULT 0,
		completion_tokens INT NOT NULL DEFAULT 0,
		total_tokens INT NOT NULL DEFAULT 0,
		estimated_cost VARCHAR(32) NOT NULL DEFAULT '0',
		generate_status VARCHAR(20) NOT NULL DEFAULT 'succeeded',
		error_message TEXT,
		generated_at DATETIME NOT NULL,
		UNIQUE KEY uk_user_industry_date (generated_by_user_id, industry_code, data_date),
		INDEX idx_industry_data_date (data_date)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_industry_daily_requests (
		id VARCHAR(64) PRIMARY KEY,
		user_id VARCHAR(64) NOT NULL,
		merchant_id VARCHAR(64) NOT NULL,
		industry_code VARCHAR(64) NOT NULL,
		request_date DATE NOT NULL,
		data_id VARCHAR(64) NOT NULL,
		is_generator TINYINT NOT NULL DEFAULT 0,
		tokens_used INT NOT NULL DEFAULT 0,
		estimated_cost VARCHAR(32) NOT NULL DEFAULT '0',
		charged TINYINT NOT NULL DEFAULT 1,
		requested_at DATETIME NOT NULL,
		UNIQUE KEY uk_user_industry_date (user_id, industry_code, request_date),
		INDEX idx_user_industry_request_date (user_id, request_date),
		INDEX idx_user_industry_data (data_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 市场指数：行业隔离迁移（industry_market_index 加 industry_code 列 + 改唯一键）──
	// 1) 加 industry_code 列（幂等）
	if err := addColumnIfMissing(db, "industry_market_index", "industry_code",
		"ALTER TABLE industry_market_index ADD COLUMN industry_code VARCHAR(64) NOT NULL DEFAULT '' AFTER index_date"); err != nil {
		return err
	}
	// 2) 回填：现存大闸蟹数据归到 fresh_food 行业（仅更新空值行，幂等）
	if _, err := db.Exec("UPDATE industry_market_index SET industry_code = 'fresh_food' WHERE industry_code = ''"); err != nil {
		return err
	}
	// 3) 用户隔离迁移：加 user_id 列（幂等）
	if err := addColumnIfMissing(db, "industry_market_index", "user_id",
		"ALTER TABLE industry_market_index ADD COLUMN user_id VARCHAR(64) NOT NULL DEFAULT '' AFTER id"); err != nil {
		return err
	}
	// 4) 替换唯一键：uk_industry_date(industry_code, index_date) → uk_user_industry_date(user_id, industry_code, index_date)
	//    必须在建新键之后再做存量复制（INSERT IGNORE 依赖新唯一键做幂等去重）。
	dropIndexIfExists(db, "industry_market_index", "uk_industry_date")
	if err := addIndexIfMissing(db, "uk_user_industry_date",
		"CREATE UNIQUE INDEX uk_user_industry_date ON industry_market_index (user_id, industry_code, index_date)"); err != nil {
		return err
	}
	// 5) 存量复制：把行业级行复制给每个绑定该行业的用户（INSERT IGNORE 幂等，重复重启不会重复复制）；
	//    复制完成后清理无主的 user_id='' 旧行。
	if _, err := db.Exec(`INSERT IGNORE INTO industry_market_index
		(id, user_id, industry_code, index_date, overall_index, fresh_aquatic_index, hairy_crab_index,
		 gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, key_factors,
		 analysis_summary, total_gmv, order_count, avg_price, active_merchants, conversion_rate,
		 hot_category, generated_at)
		SELECT CONCAT('mki_u', b.user_id, '_', SUBSTR(src.id, 4)), b.user_id, src.industry_code, src.index_date,
		       src.overall_index, src.fresh_aquatic_index, src.hairy_crab_index, src.gift_voucher_index,
		       src.gift_package_index, src.is_predicted, src.trend_direction, src.change_rate, src.key_factors,
		       src.analysis_summary, src.total_gmv, src.order_count, src.avg_price, src.active_merchants,
		       src.conversion_rate, src.hot_category, src.generated_at
		FROM industry_market_index src
		JOIN user_industry_bindings b ON b.industry_code = src.industry_code
		WHERE src.user_id = ''`); err != nil {
		return err
	}
	if _, err := db.Exec("DELETE FROM industry_market_index WHERE user_id = ''"); err != nil {
		return err
	}
	// 6) 兼容更早的旧键（老库残留时清理）
	if err := dropIndexIfExists(db, "industry_market_index", "uk_market_date"); err != nil {
		return err
	}

	// ── 提示词库：硬编码提示词统一交由 DB 存储，改动直接更新本表即生效 ──
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS ai_prompts (
		id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
		prompt_key VARCHAR(128) NOT NULL,
		category VARCHAR(64) NOT NULL DEFAULT 'general',
		content LONGTEXT NOT NULL,
		description VARCHAR(255) NOT NULL DEFAULT '',
		is_active TINYINT(1) NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE KEY uk_ai_prompts_key (prompt_key),
		INDEX idx_ai_prompts_category (category)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 用户页面权限：管理员对每个用户独立配置可访问的页面（前端导航项）──
	// page_id 对应用户前端 Sidebar 导航叶子节点 id；未配置记录的用户默认仅开放 dashboard。
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS user_page_permissions (
		id VARCHAR(64) PRIMARY KEY,
		user_id VARCHAR(64) NOT NULL,
		page_id VARCHAR(64) NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		INDEX idx_user_page_permissions_user (user_id),
		UNIQUE KEY uk_user_page_permissions_user_page (user_id, page_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 用户套餐（唯一套餐主数据，2026-09-20 统一）：套餐 = 页面访问权限组 + AI 额度，
	// 切换套餐即批量覆盖用户页面权限；plan_definitions 退役为历史/兜底 ──
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS page_permission_plans (
		id VARCHAR(64) PRIMARY KEY,
		plan_code VARCHAR(64) NOT NULL UNIQUE,
		plan_name VARCHAR(128) NOT NULL,
		description VARCHAR(500) NOT NULL DEFAULT '',
		page_ids JSON NOT NULL,
		monthly_request_limit INT NOT NULL DEFAULT 0,
		monthly_token_limit BIGINT NOT NULL DEFAULT 0,
		monthly_cost_limit DECIMAL(14,6) NOT NULL DEFAULT 0,
		max_shop_count INT NOT NULL DEFAULT 1,
		allow_advanced_workflow TINYINT(1) NOT NULL DEFAULT 0,
		allow_premium_model TINYINT(1) NOT NULL DEFAULT 0,
		is_active TINYINT(1) NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		INDEX idx_page_permission_plans_active (is_active)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	// 老库自动补列：用户套餐额度字段
	for _, column := range []struct{ name, ddl string }{
		{"monthly_request_limit", "ALTER TABLE page_permission_plans ADD COLUMN monthly_request_limit INT NOT NULL DEFAULT 0 AFTER page_ids"},
		{"monthly_token_limit", "ALTER TABLE page_permission_plans ADD COLUMN monthly_token_limit BIGINT NOT NULL DEFAULT 0 AFTER monthly_request_limit"},
		{"monthly_cost_limit", "ALTER TABLE page_permission_plans ADD COLUMN monthly_cost_limit DECIMAL(14,6) NOT NULL DEFAULT 0 AFTER monthly_token_limit"},
		{"max_shop_count", "ALTER TABLE page_permission_plans ADD COLUMN max_shop_count INT NOT NULL DEFAULT 1 AFTER monthly_cost_limit"},
		{"allow_advanced_workflow", "ALTER TABLE page_permission_plans ADD COLUMN allow_advanced_workflow TINYINT(1) NOT NULL DEFAULT 0 AFTER max_shop_count"},
		{"allow_premium_model", "ALTER TABLE page_permission_plans ADD COLUMN allow_premium_model TINYINT(1) NOT NULL DEFAULT 0 AFTER allow_advanced_workflow"},
	} {
		if err := addColumnIfMissing(db, "page_permission_plans", column.name, column.ddl); err != nil {
			return err
		}
	}

	// ── 客户端开发模式密码：管理后台可配置多个，所有用户通用；客户端开启开发模式时校验 ──
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS dev_mode_passwords (
		id VARCHAR(64) PRIMARY KEY,
		password VARCHAR(255) NOT NULL,
		enabled TINYINT(1) NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		INDEX idx_dev_mode_passwords_enabled (enabled)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 行业榜单快照：客户端采集的商智行业榜单（品牌/店铺/商品榜/子行业排名/热门关键词）按行业落快照，
	// 作为行业数据生成与细分行业分析的真实数据锚点（替代 AI 凭空生成）──
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS industry_rank_snapshots (
		id VARCHAR(64) PRIMARY KEY,
		industry_code VARCHAR(64) NOT NULL,
		fact_date DATE NOT NULL,
		source_merchant_id VARCHAR(64) NOT NULL DEFAULT '',
		source_shop_id VARCHAR(64) NOT NULL DEFAULT '',
		rank_json LONGTEXT,
		index_json LONGTEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE KEY uk_merchant_industry_rank_date (source_merchant_id, industry_code, fact_date),
		INDEX idx_industry_rank_date (fact_date)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 细分行业分析：大行业大盘数据 × 细分行业小盘数据耦合分析结果（图表数据 + 文本章节）──
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS sub_industry_analysis (
		id VARCHAR(64) PRIMARY KEY,
		industry_code VARCHAR(64) NOT NULL,
		sub_industry VARCHAR(100) NOT NULL,
		data_date DATE NOT NULL,
		generate_status VARCHAR(20) NOT NULL DEFAULT 'succeeded',
		result_json LONGTEXT,
		error_message TEXT,
		generated_by_user_id VARCHAR(64) NOT NULL DEFAULT '',
		generated_by_merchant_id VARCHAR(64) NOT NULL DEFAULT '',
		model_name VARCHAR(100) NOT NULL DEFAULT '',
		model_preset VARCHAR(50) NOT NULL DEFAULT '',
		prompt_tokens INT NOT NULL DEFAULT 0,
		completion_tokens INT NOT NULL DEFAULT 0,
		total_tokens INT NOT NULL DEFAULT 0,
		estimated_cost VARCHAR(32) NOT NULL DEFAULT '0',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE KEY uk_user_sub_industry_analysis (generated_by_user_id, industry_code, sub_industry, data_date),
		INDEX idx_sub_industry_analysis_date (data_date)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// ── 用户数据隔离迁移（2026-09-13）：行业数据/榜单快照/细分分析原按行业共享，
	// 同行业多用户互相覆盖、互看报告（A 用户的报告混入 B 用户的采集数据）。
	// 三张表唯一键统一加入归属维度：industry_daily_data/sub_industry_analysis 按
	// generated_by_user_id 隔离，industry_rank_snapshots 按 source_merchant_id 隔离。
	// 存量行已含归属值，直接换键即可，无需数据回填。
	if err := dropIndexIfExists(db, "industry_daily_data", "uk_industry_date"); err != nil {
		return err
	}
	if err := addIndexIfMissing(db, "uk_user_industry_date",
		`ALTER TABLE industry_daily_data ADD UNIQUE KEY uk_user_industry_date (generated_by_user_id, industry_code, data_date)`); err != nil {
		return err
	}
	if err := dropIndexIfExists(db, "industry_rank_snapshots", "uk_industry_rank_date"); err != nil {
		return err
	}
	if err := addIndexIfMissing(db, "uk_merchant_industry_rank_date",
		`ALTER TABLE industry_rank_snapshots ADD UNIQUE KEY uk_merchant_industry_rank_date (source_merchant_id, industry_code, fact_date)`); err != nil {
		return err
	}
	if err := dropIndexIfExists(db, "sub_industry_analysis", "uk_sub_industry_analysis"); err != nil {
		return err
	}
	if err := addIndexIfMissing(db, "uk_user_sub_industry_analysis",
		`ALTER TABLE sub_industry_analysis ADD UNIQUE KEY uk_user_sub_industry_analysis (generated_by_user_id, industry_code, sub_industry, data_date)`); err != nil {
		return err
	}

	// ── 页级采集台账与补采（2026-09-14 Phase 2）──
	// collect_page_runs：页级采集结果台账（每商户 × 每数据日 × 每页面一行）。
	// 采集服务每上报一个页面结果即 UPSERT 本表，记录 success/failed 与累计失败次数
	// （retry_count，成功后清零），供补采拉取待补页清单，实现「部分页失败 → 定向补偿
	// 采集」的闭环。快照类附加页（jdm_home 京麦首页实时快照 / overview 商智经营概览
	// 最近一天快照）不属于昨日流程组页面，不入台账。
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS collect_page_runs (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  merchant_id VARCHAR(64) NOT NULL,
  shop_id VARCHAR(64) NOT NULL DEFAULT '',
  fact_date DATE NOT NULL,
  flow_code VARCHAR(64) NOT NULL DEFAULT '',
  page_url VARCHAR(512) NOT NULL,
  page_type VARCHAR(128) NOT NULL DEFAULT '',
  seq INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT 'failed' COMMENT 'success 成功 / failed 失败',
  error_message VARCHAR(1024) NOT NULL DEFAULT '',
  retry_count INT NOT NULL DEFAULT 0 COMMENT '累计失败次数（成功后清零）',
  last_run_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uk_cpr_merchant_date_url (merchant_id, fact_date, page_url),
  INDEX idx_cpr_pending (status, fact_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}

	// collect_flow_runs 补 trigger_type：区分 daily/manual/first_login/retry 等触发方式，
	// 补采运行可与管理端排障视角区分，也避免补采被误计入每日采集去重口径。
	if err := addColumnIfMissing(db, "collect_flow_runs", "trigger_type",
		"ALTER TABLE collect_flow_runs ADD COLUMN trigger_type VARCHAR(32) NOT NULL DEFAULT '' AFTER flow_version"); err != nil {
		return err
	}

	// merchant_daily_data 完整性列：flow_daily 当日期望页数/成功页数/失败页数快照，
	// 供管理端与门控快速判定当日数据完备性（避免解析 LONGTEXT raw_json）。
	if err := addColumnIfMissing(db, "merchant_daily_data", "pages_total",
		"ALTER TABLE merchant_daily_data ADD COLUMN pages_total INT NOT NULL DEFAULT 0 COMMENT '当日期望页面总数（页级台账口径）' AFTER source_ref"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "merchant_daily_data", "pages_success",
		"ALTER TABLE merchant_daily_data ADD COLUMN pages_success INT NOT NULL DEFAULT 0 COMMENT '成功页数' AFTER pages_total"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "merchant_daily_data", "pages_failed",
		"ALTER TABLE merchant_daily_data ADD COLUMN pages_failed INT NOT NULL DEFAULT 0 COMMENT '失败页数' AFTER pages_success"); err != nil {
		return err
	}

	// 一次性回填：collect_flow_runs.pages_result_json 页级结果 → collect_page_runs 台账
	//（表为空时执行；存量失败页自动进入补采候选）。
	if err := backfillCollectPageRuns(db); err != nil {
		return err
	}
	// 一次性回填：merchant_daily_data.pages_*（flow_daily 行，pages_total=0 时从 raw_json 统计）。
	if err := backfillDailyDataPageCounts(db); err != nil {
		return err
	}

	return nil
}

// upgradeColumnToLongText 把指定列升级为 LONGTEXT，仅在当前类型不是 LONGTEXT 时才执行；
// 已经是 LONGTEXT 直接跳过，避免无意义的 ALTER；MEDIUMTEXT 也会被升上去。
func upgradeColumnToLongText(db *sql.DB, table, column string) error {
	var dataType string
	err := db.QueryRow(`SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column).Scan(&dataType)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if normalized == "longtext" {
		return nil
	}
	ddl := fmt.Sprintf(`ALTER TABLE %s MODIFY COLUMN %s LONGTEXT NOT NULL`, table, column)
	if _, err := db.Exec(ddl); err != nil {
		return fmt.Errorf("upgrade %s.%s to LONGTEXT failed: %w", table, column, err)
	}
	return nil
}

func addColumnIfMissing(db *sql.DB, table, column, ddl string) error {
	var exists int
	err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, column).Scan(&exists)
	if err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	_, err = db.Exec(ddl)
	return err
}

// upgradeColumnToTextType 把指定列升级为 TEXT 类型，仅在当前类型不是 TEXT/LONGTEXT/MEDIUMTEXT 时才执行。
// 用于加宽 VARCHAR 列以容纳加密后的密文。
func upgradeColumnToTextType(db *sql.DB, table, column string) error {
	var dataType string
	err := db.QueryRow(`SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column).Scan(&dataType)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if normalized == "text" || normalized == "mediumtext" || normalized == "longtext" {
		return nil
	}
	ddl := fmt.Sprintf(`ALTER TABLE %s MODIFY COLUMN %s TEXT NOT NULL`, table, column)
	if _, err := db.Exec(ddl); err != nil {
		return fmt.Errorf("upgrade %s.%s to TEXT failed: %w", table, column, err)
	}
	return nil
}

func addIndexIfMissing(db *sql.DB, indexName, ddl string) error {
	// 2026-09-13 修复：改为直接执行 DDL 并容错 Duplicate key name。
	// 旧实现按 INDEX_NAME 全库查重（未限定 TABLE_NAME），同名索引出现在其他表上
	// （如 user_industry_daily_requests 与 industry_daily_data 都有 uk_user_industry_date）
	// 会误判已存在而跳过创建，导致 industry_daily_data 缺失按用户隔离的唯一键。
	_, err := db.Exec(ddl)
	if err != nil && strings.Contains(err.Error(), "Duplicate key name") {
		return nil
	}
	return err
}

// dropIndexIfExists 删除指定索引（仅在 information_schema 中存在时执行）。
// 用于迁移阶段把旧唯一键替换为新结构，幂等可重复执行。
func dropIndexIfExists(db *sql.DB, table, indexName string) error {
	var exists int
	err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?`, table, indexName).Scan(&exists)
	if err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", table, indexName))
	return err
}

func tableEmpty(tx *sql.Tx, table string) (bool, error) {
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

func recordExistsTx(tx *sql.Tx, table, id string) (bool, error) {
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func ensureWorkflowSeedTx(tx *sql.Tx, item workflowRecord, now time.Time) error {
	exists, err := recordExistsTx(tx, "workflows", item.ID)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.Exec(`UPDATE workflows
			SET workflow_code = ?, biz_module = ?, request_type = ?, match_priority = ?
			WHERE id = ?`,
			item.WorkflowCode, item.BizModule, item.RequestType, item.MatchPriority, item.ID)
		return err
	}
	_, err = tx.Exec(`INSERT INTO workflows (id, workflow_code, biz_module, request_type, workflow_name, category, version, runtime, status, match_priority, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.WorkflowCode, item.BizModule, item.RequestType, item.WorkflowName, item.Category, item.Version, item.Runtime, item.Status, item.MatchPriority, now)
	return err
}

func ensureWorkflowVersionSeedTx(tx *sql.Tx, item workflowVersionSeed) error {
	exists, err := recordExistsTx(tx, "workflow_versions", item.ID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = tx.Exec(`INSERT INTO workflow_versions (id, workflow_id, version_no, status, definition_json, change_log, created_by, reviewed_by, published_by, published_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.WorkflowID, item.VersionNo, item.Status, item.DefinitionJSON, item.ChangeLog, item.CreatedBy, item.ReviewedBy, item.PublishedBy, item.PublishedAt, item.CreatedAt)
	return err
}

func ensureBusinessEntrySeedTx(tx *sql.Tx, item businessEntrySeed, now time.Time) error {
	exists, err := recordExistsTx(tx, "business_entries", item.ID)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.Exec(`UPDATE business_entries
			SET entry_code = ?, route_path = ?, entry_name = ?, description = ?, biz_module = ?, request_type = ?, default_title = ?,
				bound_workflow_id = ?, bound_workflow_version_id = ?, status = ?, allow_upload = ?, sort_no = ?, updated_at = ?
			WHERE id = ?`,
			item.EntryCode, item.RoutePath, item.EntryName, item.Description, item.BizModule, item.RequestType, item.DefaultTitle,
			item.BoundWorkflowID, item.BoundWorkflowVersionID, item.Status, item.AllowUpload, item.SortNo, now, item.ID)
		return err
	}
	_, err = tx.Exec(`INSERT INTO business_entries (id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.EntryCode, item.RoutePath, item.EntryName, item.Description, item.BizModule, item.RequestType, item.DefaultTitle,
		item.BoundWorkflowID, item.BoundWorkflowVersionID, item.Status, item.AllowUpload, item.SortNo, now, now)
	return err
}

func ensureAdminUserSeedTx(tx *sql.Tx, user adminUser, now time.Time) error {
	var existingID string
	err := tx.QueryRow(`SELECT id FROM admin_users WHERE username = ? LIMIT 1`, user.Username).Scan(&existingID)
	if err == sql.ErrNoRows {
		passwordHash, err := hashPassword(user.Password)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO admin_users (id, username, password, name, role, email, phone, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			user.ID, user.Username, passwordHash, user.Name, user.Role, user.Email, user.Phone, now, now)
		return err
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE admin_users
		SET name = ?, role = ?, email = ?, phone = ?, updated_at = ?
		WHERE username = ?`,
		user.Name, user.Role, user.Email, user.Phone, now, user.Username)
	return err
}

func syncMerchantUserProfilesTx(tx *sql.Tx, now time.Time) error {
	rows, err := tx.Query(`SELECT
		u.id,
		u.merchant_id,
		COALESCE(NULLIF(m.merchant_no, ''), '') AS merchant_no,
		COALESCE(NULLIF(m.merchant_name, ''), NULLIF(u.merchant_name, ''), u.display_name, u.username) AS merchant_name,
		COALESCE(NULLIF(m.status, ''), 'active') AS merchant_status,
		COALESCE(NULLIF(u.contact_name, ''), NULLIF(m.contact_name, ''), NULLIF(u.display_name, ''), '') AS contact_name,
		COALESCE(NULLIF(u.contact_phone, ''), NULLIF(m.contact_phone, ''), NULLIF(u.phone, ''), '') AS contact_phone,
		COALESCE((
			SELECT s.id
			FROM shops s
			WHERE s.merchant_id = u.merchant_id
			ORDER BY
				CASE WHEN s.bind_status = 'bound' THEN 0 ELSE 1 END,
				CASE WHEN s.status = 'active' THEN 0 ELSE 1 END,
				s.updated_at DESC,
				s.created_at DESC
			LIMIT 1
		), '') AS primary_shop_id,
		COALESCE((
			SELECT s.shop_name
			FROM shops s
			WHERE s.merchant_id = u.merchant_id
			ORDER BY
				CASE WHEN s.bind_status = 'bound' THEN 0 ELSE 1 END,
				CASE WHEN s.status = 'active' THEN 0 ELSE 1 END,
				s.updated_at DESC,
				s.created_at DESC
			LIMIT 1
		), '') AS primary_shop_name
		FROM merchant_users u
		LEFT JOIN merchants m ON m.id = u.merchant_id`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type merchantUserProfile struct {
		userID          string
		merchantID      string
		merchantNo      string
		merchantName    string
		merchantStatus  string
		contactName     string
		contactPhone    string
		primaryShopID   string
		primaryShopName string
	}

	profiles := make([]merchantUserProfile, 0)
	for rows.Next() {
		var item merchantUserProfile
		if err := rows.Scan(
			&item.userID,
			&item.merchantID,
			&item.merchantNo,
			&item.merchantName,
			&item.merchantStatus,
			&item.contactName,
			&item.contactPhone,
			&item.primaryShopID,
			&item.primaryShopName,
		); err != nil {
			return err
		}
		profiles = append(profiles, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, item := range profiles {
		// 绑定店铺ID 仅在为空时回填：该字段已开放管理后台设置（采集身份强校验依据），
		// 每次启动不得用 shops 表记录无条件覆盖管理员设定的值（如数字商家ID）。
		if _, err := tx.Exec(`UPDATE merchant_users
			SET merchant_no = ?, merchant_name = ?, merchant_status = ?, contact_name = ?, contact_phone = ?,
				primary_shop_name = CASE WHEN COALESCE(primary_shop_id, '') = '' THEN ? ELSE primary_shop_name END,
				primary_shop_id = CASE WHEN COALESCE(primary_shop_id, '') = '' THEN ? ELSE primary_shop_id END,
				updated_at = ?
			WHERE id = ?`,
			fallbackText(strings.TrimSpace(item.merchantNo), buildMerchantNo(item.merchantID)),
			fallbackText(strings.TrimSpace(item.merchantName), item.merchantID),
			fallbackText(strings.TrimSpace(item.merchantStatus), "active"),
			strings.TrimSpace(item.contactName),
			strings.TrimSpace(item.contactPhone),
			strings.TrimSpace(item.primaryShopName),
			strings.TrimSpace(item.primaryShopID),
			now,
			item.userID,
		); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`UPDATE merchant_tag_bindings b
		INNER JOIN merchant_users u ON u.merchant_id = b.merchant_id
		SET b.user_id = u.id
		WHERE b.user_id = ''`); err != nil {
		return err
	}
	return nil
}

func seedDatabase(db *sql.DB) error {
	now := time.Now().UTC()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	aiEngineerPasswordHash, err := hashPassword("ai_engineer")
	if err != nil {
		return err
	}

	if _, err := tx.Exec(`UPDATE admin_users SET role = 'super_admin', name = '总管理员', updated_at = ? WHERE role IN ('admin', 'ops_admin')`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE admin_users SET username = 'ai_engineer', password = ?, name = 'AI工程师', role = 'ai_engineer', email = 'ai-engineer@datanexus.local', updated_at = ? WHERE username = 'service'`, aiEngineerPasswordHash, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE admin_users SET role = 'ai_engineer', updated_at = ? WHERE role IN ('ops_manager', 'ops_support')`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE admin_users SET role = 'finance', name = '财务', email = 'finance@datanexus.local', updated_at = ? WHERE role = 'ops_auditor'`, now); err != nil {
		return err
	}
	for _, user := range defaultUsers() {
		if err := ensureAdminUserSeedTx(tx, user, now); err != nil {
			return err
		}
	}

	if empty, err := tableEmpty(tx, "merchant_users"); err != nil {
		return err
	} else if empty {
		for _, user := range defaultMerchantUsers() {
			passwordHash, err := hashPassword(user.Password)
			if err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO merchant_users (id, merchant_id, merchant_name, username, password, display_name, role_code, email, phone, status, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				user.ID, user.MerchantID, user.MerchantName, user.Username, passwordHash, user.DisplayName, user.RoleCode, user.Email, user.Phone, user.Status, now, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "merchants"); err != nil {
		return err
	} else if empty {
		for _, merchant := range defaultMerchants() {
			_, err = tx.Exec(`INSERT INTO merchants (id, merchant_no, merchant_name, status, plan_type, contact_name, contact_phone, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				merchant.ID, merchant.MerchantNo, merchant.MerchantName, merchant.Status, merchant.PlanType, merchant.ContactName, merchant.ContactPhone, now, now)
			if err != nil {
				return err
			}
		}
	}
	rows, err := tx.Query(`SELECT merchant_id, MAX(merchant_name) AS merchant_name, MAX(display_name) AS contact_name, MAX(phone) AS contact_phone
		FROM merchant_users GROUP BY merchant_id`)
	if err != nil {
		return err
	}
	type merchantSeedProfile struct {
		merchantID   string
		merchantName string
		contactName  string
		contactPhone string
	}
	merchantProfiles := make([]merchantSeedProfile, 0)
	for rows.Next() {
		var item merchantSeedProfile
		if err := rows.Scan(&item.merchantID, &item.merchantName, &item.contactName, &item.contactPhone); err != nil {
			rows.Close()
			return err
		}
		// phone 字段已加密，需解密后再写入 merchants 表（merchants 存明文）
		item.contactPhone = decryptField(item.contactPhone)
		merchantProfiles = append(merchantProfiles, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, item := range merchantProfiles {
		_, err = tx.Exec(`INSERT INTO merchants (id, merchant_no, merchant_name, status, plan_type, contact_name, contact_phone, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				merchant_name = VALUES(merchant_name),
				contact_name = CASE WHEN merchants.contact_name = '' THEN VALUES(contact_name) ELSE merchants.contact_name END,
				contact_phone = CASE WHEN merchants.contact_phone = '' THEN VALUES(contact_phone) ELSE merchants.contact_phone END`,
			item.merchantID, buildMerchantNo(item.merchantID), fallbackText(item.merchantName, item.merchantID), "active", "", strings.TrimSpace(item.contactName), strings.TrimSpace(item.contactPhone), now, now)
		if err != nil {
			return err
		}
	}

	if empty, err := tableEmpty(tx, "shops"); err != nil {
		return err
	} else if empty {
		for _, shop := range defaultMerchantShops() {
			_, err = tx.Exec(`INSERT INTO shops (id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				shop.ID, shop.MerchantID, shop.JDShopID, shop.ShopName, shop.ShopType, shop.Status, shop.BindStatus, now, now)
			if err != nil {
				return err
			}
		}
	}
	if err := syncMerchantUserProfilesTx(tx, now); err != nil {
		return err
	}

	if empty, err := tableEmpty(tx, "tickets"); err != nil {
		return err
	} else if empty {
		for _, ticket := range defaultTickets() {
			attachmentsJSON, err := json.Marshal(ticket.Attachments)
			if err != nil {
				return err
			}
			slaJSON, err := json.Marshal(ticket.SLA)
			if err != nil {
				return err
			}

			_, err = tx.Exec(`INSERT INTO tickets (id, ticket_no, merchant_id, shop_id, title, merchant_name, creator_name, creator_user_id, ticket_type, priority, status, assignee_name, description, contact_phone, source_client, is_business_blocked, reopen_count, urge_count, attachments_json, sla_json, internal_note_draft, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				ticket.ID, ticket.TicketNo, "", ticket.ShopID, ticket.Title, ticket.MerchantName, "", "", "", ticket.Priority, ticket.Status, ticket.AssigneeName, ticket.Description,
				"", "seed", false, 0, 0, string(attachmentsJSON), string(slaJSON), ticket.InternalNoteDraft, now, now)
			if err != nil {
				return err
			}

			for index, item := range ticket.Timeline {
				_, err = tx.Exec(`INSERT INTO ticket_timelines (id, ticket_id, label, content, sort_order, created_at)
					VALUES (?, ?, ?, ?, ?, ?)`,
					fmt.Sprintf("%s-timeline-%d", ticket.ID, index+1), ticket.ID, item.Label, item.Content, (index+1)*10, now.Add(time.Duration(index)*time.Minute))
				if err != nil {
					return err
				}
			}

			for index, note := range ticket.InternalNotes {
				noteTime, parseErr := time.ParseInLocation("2006-01-02 15:04", note.CreatedAt, time.UTC)
				if parseErr != nil {
					noteTime = now.Add(time.Duration(index) * time.Minute)
				}
				_, err = tx.Exec(`INSERT INTO ticket_internal_notes (id, ticket_id, content, created_at, author)
					VALUES (?, ?, ?, ?, ?)`,
					note.ID, ticket.ID, note.Content, noteTime, note.Author)
				if err != nil {
					return err
				}
			}
		}
	}

	if _, err := tableEmpty(tx, "workflows"); err != nil {
		return err
	}
	for _, item := range defaultWorkflows() {
		if err := ensureWorkflowSeedTx(tx, item, now); err != nil {
			return err
		}
	}

	if _, err := tableEmpty(tx, "business_entries"); err != nil {
		return err
	}
	for _, item := range defaultBusinessEntries() {
		if err := ensureBusinessEntrySeedTx(tx, item, now); err != nil {
			return err
		}
	}

	if _, err := tableEmpty(tx, "workflow_versions"); err != nil {
		return err
	}
	for _, item := range defaultWorkflowVersions() {
		if err := ensureWorkflowVersionSeedTx(tx, item); err != nil {
			return err
		}
	}

	if empty, err := tableEmpty(tx, "workflow_reviews"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultWorkflowReviews() {
			_, err = tx.Exec(`INSERT INTO workflow_reviews (id, workflow_version_id, reviewer_name, review_status, review_comment, created_at)
				VALUES (?, ?, ?, ?, ?, ?)`,
				item.ID, item.WorkflowVersionID, item.ReviewerName, item.ReviewStatus, item.ReviewComment, item.CreatedAt)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "workflow_test_runs"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultWorkflowTestRuns() {
			_, err = tx.Exec(`INSERT INTO workflow_test_runs (id, workflow_version_id, test_type, test_status, summary, operator_name, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.WorkflowVersionID, item.TestType, item.TestStatus, item.Summary, item.OperatorName, item.CreatedAt)
			if err != nil {
				return err
			}
		}
	}

	// 2026-06 模型清单扩容：清空旧 ai-model-1..4 条目，重新灌入 defaultAIModelConfigs()，
	// 这样新部署和老部署的 ai_model_configs 内容最终一致。
	if _, err := tx.Exec(`DELETE FROM ai_model_configs WHERE id IN
		('ai-model-1','ai-model-2','ai-model-3','ai-model-4','ai-model-5','ai-model-6','ai-model-7','ai-model-8')`); err != nil {
		return err
	}
	if empty, err := tableEmpty(tx, "ai_model_configs"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultAIModelConfigs() {
			_, err = tx.Exec(`INSERT INTO ai_model_configs (id, provider_code, model_name, display_name, input_unit_price, output_unit_price,
				max_context_tokens, supports_stream, supports_tools, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.ProviderCode, item.ModelName, item.DisplayName, item.InputUnitPrice, item.OutputUnitPrice,
				item.MaxContextTokens, boolToInt(item.SupportsStream), boolToInt(item.SupportsTools), boolToInt(item.IsActive), now, now)
			if err != nil {
				return err
			}
		}
	} else {
		// 已有数据：补齐新增的 model_id，存在的则忽略（model_name 唯一约束兜底）
		for _, item := range defaultAIModelConfigs() {
			if _, err := tx.Exec(`INSERT IGNORE INTO ai_model_configs (id, provider_code, model_name, display_name, input_unit_price, output_unit_price,
				max_context_tokens, supports_stream, supports_tools, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.ProviderCode, item.ModelName, item.DisplayName, item.InputUnitPrice, item.OutputUnitPrice,
				item.MaxContextTokens, boolToInt(item.SupportsStream), boolToInt(item.SupportsTools), boolToInt(item.IsActive), now, now); err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "ai_model_presets"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultAIModelPresets() {
			_, err = tx.Exec(`INSERT INTO ai_model_presets (id, preset_code, preset_name, default_model_name, temperature, max_tokens,
				timeout_ms, retry_limit, fallback_model_name, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.PresetCode, item.PresetName, item.DefaultModelName, item.Temperature, item.MaxTokens,
				item.TimeoutMS, item.RetryLimit, item.FallbackModelName, boolToInt(item.IsActive), now, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "ai_quota_rules"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultAIQuotaRules() {
			_, err = tx.Exec(`INSERT INTO ai_quota_rules (id, scope_type, scope_id, biz_module, daily_request_limit, daily_token_limit,
				monthly_cost_limit, is_active, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.ScopeType, item.ScopeID, item.BizModule, item.DailyRequestLimit, item.DailyTokenLimit, item.MonthlyCostLimit, boolToInt(item.IsActive), now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "plan_definitions"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultPlanDefinitions() {
			_, err = tx.Exec(`INSERT INTO plan_definitions (id, plan_code, plan_name, plan_level, monthly_request_limit, monthly_token_limit,
				monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.PlanCode, item.PlanName, item.PlanLevel, item.MonthlyRequestLimit, item.MonthlyTokenLimit, item.MonthlyCostLimit,
				item.MaxShopCount, boolToInt(item.AllowAdvancedWorkflow), boolToInt(item.AllowPremiumModel), boolToInt(item.IsActive), now, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "merchant_plans"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultMerchantPlans() {
			var expiredAt interface{}
			if item.ExpiredAt != nil {
				expiredAt = *item.ExpiredAt
			}
			_, err = tx.Exec(`INSERT INTO merchant_plans (id, merchant_id, plan_id, status, started_at, expired_at, auto_renew, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.MerchantID, item.PlanID, item.Status, item.StartedAt, expiredAt, boolToInt(item.AutoRenew), now, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "ai_budget_rules"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultAIBudgetRules() {
			_, err = tx.Exec(`INSERT INTO ai_budget_rules (id, scope_type, scope_id, budget_type, budget_amount, warn_threshold_json, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.ScopeType, item.ScopeID, item.BudgetType, item.BudgetAmount, encodeWarnThresholds(item.WarnThresholds), boolToInt(item.IsActive), now, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "ai_preset_access_rules"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultAIPresetAccessRules() {
			_, err = tx.Exec(`INSERT INTO ai_preset_access_rules (id, subject_type, subject_code, preset_code, effect, created_at)
				VALUES (?, ?, ?, ?, ?, ?)`,
				item.ID, item.SubjectType, item.SubjectCode, item.PresetCode, item.Effect, now)
			if err != nil {
				return err
			}
		}
	}

	if empty, err := tableEmpty(tx, "data_field_mappings"); err != nil {
		return err
	} else if empty {
		for _, item := range defaultDataFieldMappings() {
			_, err = tx.Exec(`INSERT INTO data_field_mappings (id, source_type, source_field_name, standard_field_name, data_type, transform_rule, is_required, is_kept, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID, item.SourceType, item.SourceFieldName, item.StandardFieldName, item.DataType, item.TransformRule, boolToInt(item.IsRequired), boolToInt(item.IsKept), now, now)
			if err != nil {
				return err
			}
		}
	}

	if err := ensureMerchantTagSeedsTx(tx, now); err != nil {
		return err
	}

	if err := ensureNotificationTemplateSeedsTx(tx, now); err != nil {
		return err
	}
	if err := ensureNotificationSeedsTx(tx, now); err != nil {
		return err
	}

	if err := ensureWorkflowNodeTemplateSeedsTx(tx, now); err != nil {
		return err
	}

	if err := ensureKnowledgeDocumentSeedsTx(tx, now); err != nil {
		return err
	}

	if err := ensureTrainingSampleSeedsTx(tx, now); err != nil {
		return err
	}

	if err := ensureEvaluationSetSeedsTx(tx, now); err != nil {
		return err
	}

	// 行业类目种子数据：与京东平台一级类目保持一致，共 28 个，幂等写入。
	if err := ensureIndustryCatalogSeedsTx(tx, now); err != nil {
		return err
	}

	return tx.Commit()
}

func (a *app) findUserByCredentials(username, password string) (*adminUser, error) {
	var user adminUser
	err := a.db.QueryRow(`SELECT id, username, password, name, role, email, phone
		FROM admin_users WHERE username = ? LIMIT 1`, username).
		Scan(&user.ID, &user.Username, &user.Password, &user.Name, &user.Role, &user.Email, &user.Phone)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	matched, upgraded, err := a.verifyPasswordAndUpgrade("admin_users", user.ID, user.Password, password)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, nil
	}
	if upgraded != "" {
		user.Password = upgraded
	}
	return &user, nil
}

func (a *app) findAdminUserByID(id string) (*adminUser, error) {
	var user adminUser
	err := a.db.QueryRow(`SELECT id, username, password, name, role, email, phone
		FROM admin_users WHERE id = ? LIMIT 1`, id).
		Scan(&user.ID, &user.Username, &user.Password, &user.Name, &user.Role, &user.Email, &user.Phone)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (a *app) findMerchantUserByCredentials(username, password string) (*merchantUser, error) {
	var user merchantUser
	err := a.db.QueryRow(`SELECT id, merchant_id, merchant_no, merchant_name, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, password, display_name, role_code, has_all_categories, email, phone, wechat, region, address, status
		FROM merchant_users WHERE username = ? AND status = 'active' LIMIT 1`, username).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.Password, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 解密联系人字段
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	matched, upgraded, err := a.verifyPasswordAndUpgrade("merchant_users", user.ID, user.Password, password)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, nil
	}
	if upgraded != "" {
		user.Password = upgraded
	}
	return &user, nil
}

func hashPassword(raw string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func isBcryptHash(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "$2a$") || strings.HasPrefix(value, "$2b$") || strings.HasPrefix(value, "$2y$")
}

func (a *app) verifyPasswordAndUpgrade(tableName, userID, storedPassword, inputPassword string) (bool, string, error) {
	if isBcryptHash(storedPassword) {
		if err := bcrypt.CompareHashAndPassword([]byte(storedPassword), []byte(inputPassword)); err != nil {
			if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				return false, "", nil
			}
			return false, "", err
		}
		return true, "", nil
	}
	if storedPassword != inputPassword {
		return false, "", nil
	}
	hashed, err := hashPassword(inputPassword)
	if err != nil {
		return true, "", err
	}
	query := fmt.Sprintf("UPDATE %s SET password = ?, updated_at = ? WHERE id = ?", tableName)
	if _, err := a.db.Exec(query, hashed, time.Now().UTC(), userID); err != nil {
		return true, "", err
	}
	return true, hashed, nil
}

// createSession 写入 admin_sessions。
//
// 口径提醒：本表日期列（expires_at / refresh_expires_at / created_at / revoked_at）统一为
// **UTC 字面量**，与 merchant_users.expires_at 等业务列的**北京字面量**口径不同（后者读取须
// 经 dbTimeToCST）。因此读取校验必须同样以 time.Now().UTC() 为基准；SQL 侧如需比较请用
// UTC_TIMESTAMP()，不可用 NOW()（NOW() 取 MySQL 会话时区，当前恰好为 UTC 才成立）。
func (a *app) createSession(token, refreshToken, userID string, expiresAt, refreshExpiresAt time.Time) error {
	_, err := a.db.Exec(`INSERT INTO admin_sessions (token, refresh_token, user_id, expires_at, refresh_expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		token, refreshToken, userID, expiresAt.UTC(), refreshExpiresAt.UTC(), time.Now().UTC())
	return err
}

func (a *app) deleteSession(token string) error {
	_, err := a.db.Exec("UPDATE admin_sessions SET revoked_at = ? WHERE token = ? AND revoked_at IS NULL", time.Now().UTC(), token)
	return err
}

func (a *app) deleteSessionByRefreshToken(refreshToken string) error {
	_, err := a.db.Exec("UPDATE admin_sessions SET revoked_at = ? WHERE refresh_token = ? AND revoked_at IS NULL", time.Now().UTC(), refreshToken)
	return err
}

// createMerchantSession 写入 merchant_sessions，口径同 admin_sessions（见 createSession）：
// 日期列为 UTC 字面量，读取校验须以 time.Now().UTC() 为基准。
func (a *app) createMerchantSession(token, refreshToken, userID string, expiresAt, refreshExpiresAt time.Time) error {
	return a.createMerchantSessionWithClient(token, refreshToken, userID, "web", expiresAt, refreshExpiresAt)
}

// createMerchantSessionWithClient 按端写入会话（client=web / miniprogram）。
// client 只用于审计与按端吊销，不参与权限判断。
func (a *app) createMerchantSessionWithClient(token, refreshToken, userID, client string, expiresAt, refreshExpiresAt time.Time) error {
	client = strings.TrimSpace(client)
	if client == "" {
		client = "web"
	}
	_, err := a.db.Exec(`INSERT INTO merchant_sessions (token, refresh_token, user_id, client, expires_at, refresh_expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		token, refreshToken, userID, client, expiresAt.UTC(), refreshExpiresAt.UTC(), time.Now().UTC())
	return err
}

// merchantSessionClientByRefreshToken 读取 refresh token 所属会话的端标识，
// 供刷新轮换时把 client 继承到新会话（旧库无该列时返回空串，由调用方回落 web）。
func (a *app) merchantSessionClientByRefreshToken(refreshToken string) (string, error) {
	var client string
	err := a.db.QueryRow(`SELECT COALESCE(client, '') FROM merchant_sessions WHERE refresh_token = ? AND revoked_at IS NULL LIMIT 1`, refreshToken).Scan(&client)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(client), nil
}

func (a *app) deleteMerchantSession(token string) error {
	_, err := a.db.Exec("UPDATE merchant_sessions SET revoked_at = ? WHERE token = ? AND revoked_at IS NULL", time.Now().UTC(), token)
	return err
}

func (a *app) deleteMerchantSessionByRefreshToken(refreshToken string) error {
	_, err := a.db.Exec("UPDATE merchant_sessions SET revoked_at = ? WHERE refresh_token = ? AND revoked_at IS NULL", time.Now().UTC(), refreshToken)
	return err
}

// invalidateMerchantRefreshToken 刷新轮换专用：**只作废旧会话的 refresh token**（防重放），
// 保留其 access token 到自身过期（到期宽限）。
//
// 背景（2026-10-18 实测）：刷新若立即整行吊销旧会话（revoked_at），客户端采集过程中周期性
// 刷新时，sidecar/采集引擎手里仍在使用的旧 access token 会瞬间失效——表现为跑到最后一步
// 入库时报「/api/analysis/ocr-summary 失败: token expired」。改为只换 refresh token 后，
// 旧 access token 可继续用到自身 2h 过期，彻底消除该竞态，且不削弱轮换的防重放语义。
// 旧值改写为不可猜的随机串（避免客户端传空 refreshToken 时按等值命中已被作废的历史行）。
func (a *app) invalidateMerchantRefreshToken(refreshToken string) error {
	replacement, err := randomToken(32)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("UPDATE merchant_sessions SET refresh_token = ? WHERE refresh_token = ? AND revoked_at IS NULL",
		"rotated-"+replacement, refreshToken)
	return err
}

func (a *app) revokeMerchantSessionsByUserID(userID string) error {
	_, err := a.db.Exec("UPDATE merchant_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL", time.Now().UTC(), userID)
	return err
}

func (a *app) findUserByToken(token string) (*adminUser, error) {
	var user adminUser
	var expiresAt time.Time
	err := a.db.QueryRow(`SELECT u.id, u.username, u.password, u.name, u.role, u.email, u.phone, s.expires_at
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.user_id
		WHERE s.token = ? AND s.revoked_at IS NULL
		LIMIT 1`, token).
		Scan(&user.ID, &user.Username, &user.Password, &user.Name, &user.Role, &user.Email, &user.Phone, &expiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// s.expires_at 为 UTC 字面量（见 createSession），故以 UTC 为基准比较，勿改为本地时间
	if expiresAt.Before(time.Now().UTC()) {
		_ = a.deleteSession(token)
		return nil, nil
	}
	return &user, nil
}

// merchantUserExpiredTime 判断 merchant_users.expires_at（NullTime）是否已过期。
// DB 字面量=北京时间，经 dbTimeToCST 还原后与当前时刻比较；NULL = 永久有效。
// 返回值：expired 是否已过期；expiresAt 解析出的北京时刻（未设置时为零值）。
func merchantUserExpiredTime(v sql.NullTime) (bool, time.Time) {
	if !v.Valid {
		return false, time.Time{}
	}
	cst := dbTimeToCST(v.Time)
	return !cst.After(time.Now()), cst
}

// merchantUserExpiry 查询用户到期时间（北京语义）；未设置返回 ok=false（永久有效）。
func (a *app) merchantUserExpiry(userID string) (time.Time, bool, error) {
	var v sql.NullTime
	err := a.db.QueryRow(`SELECT expires_at FROM merchant_users WHERE id = ? LIMIT 1`, userID).Scan(&v)
	if err != nil {
		return time.Time{}, false, err
	}
	if !v.Valid {
		return time.Time{}, false, nil
	}
	return dbTimeToCST(v.Time), true, nil
}

func (a *app) findMerchantUserByToken(token string) (*merchantUser, error) {
	var user merchantUser
	var expiresAt time.Time
	var userExpiresAt sql.NullTime
	err := a.db.QueryRow(`SELECT u.id, u.merchant_id, u.merchant_no, u.merchant_name, u.merchant_status, u.contact_name, u.contact_phone, u.primary_shop_id, u.primary_shop_name, u.username, u.password, u.display_name, u.role_code, u.has_all_categories, u.email, u.phone, u.wechat, u.region, u.address, u.status, u.expires_at, s.expires_at
		FROM merchant_sessions s
		JOIN merchant_users u ON u.id = s.user_id
		WHERE s.token = ? AND s.revoked_at IS NULL
		LIMIT 1`, token).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.Password, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status, &userExpiresAt, &expiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// s.expires_at 为 UTC 字面量（见 createMerchantSession），故以 UTC 为基准比较；
	// 紧随其后的用户到期判断走 merchantUserExpiredTime（北京口径），两者不可互换
	if expiresAt.Before(time.Now().UTC()) {
		_ = a.deleteMerchantSession(token)
		return nil, nil
	}
	if user.Status != "active" {
		_ = a.deleteMerchantSession(token)
		return nil, nil
	}
	// 用户到期拦截（2026-09-16）：到期用户的既有会话立即失效
	if expired, _ := merchantUserExpiredTime(userExpiresAt); expired {
		_ = a.deleteMerchantSession(token)
		return nil, nil
	}
	// 解密联系人字段
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	return &user, nil
}

func (a *app) findUserByRefreshToken(refreshToken string) (*adminUser, error) {
	var user adminUser
	var refreshExpiresAt time.Time
	err := a.db.QueryRow(`SELECT u.id, u.username, u.password, u.name, u.role, u.email, u.phone, s.refresh_expires_at
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.user_id
		WHERE s.refresh_token = ? AND s.revoked_at IS NULL
		LIMIT 1`, refreshToken).
		Scan(&user.ID, &user.Username, &user.Password, &user.Name, &user.Role, &user.Email, &user.Phone, &refreshExpiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// s.refresh_expires_at 为 UTC 字面量（见 createSession），同以 UTC 为基准比较
	if refreshExpiresAt.Before(time.Now().UTC()) {
		_ = a.deleteSessionByRefreshToken(refreshToken)
		return nil, nil
	}
	return &user, nil
}

func (a *app) findMerchantUserByRefreshToken(refreshToken string) (*merchantUser, error) {
	var user merchantUser
	var refreshExpiresAt time.Time
	var userExpiresAt sql.NullTime
	err := a.db.QueryRow(`SELECT u.id, u.merchant_id, u.merchant_no, u.merchant_name, u.merchant_status, u.contact_name, u.contact_phone, u.primary_shop_id, u.primary_shop_name, u.username, u.password, u.display_name, u.role_code, u.has_all_categories, u.email, u.phone, u.wechat, u.region, u.address, u.status, u.expires_at, s.refresh_expires_at
		FROM merchant_sessions s
		JOIN merchant_users u ON u.id = s.user_id
		WHERE s.refresh_token = ? AND s.revoked_at IS NULL
		LIMIT 1`, refreshToken).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.Password, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status, &userExpiresAt, &refreshExpiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// s.refresh_expires_at 为 UTC 字面量（见 createMerchantSession），同以 UTC 为基准比较
	if refreshExpiresAt.Before(time.Now().UTC()) {
		_ = a.deleteMerchantSessionByRefreshToken(refreshToken)
		return nil, nil
	}
	if user.Status != "active" {
		_ = a.deleteMerchantSessionByRefreshToken(refreshToken)
		return nil, nil
	}
	// 用户到期拦截（2026-09-16）：到期用户禁止续签会话
	if expired, _ := merchantUserExpiredTime(userExpiresAt); expired {
		_ = a.deleteMerchantSessionByRefreshToken(refreshToken)
		return nil, nil
	}
	// 解密联系人字段
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	return &user, nil
}

func (a *app) findMerchantUserByAccount(account string) (*merchantUser, error) {
	account = strings.TrimSpace(account)
	if account == "" {
		return nil, nil
	}
	var user merchantUser
	// email/phone 已加密存储，无法用于 SQL WHERE 查询；仅支持 username 查找
	err := a.db.QueryRow(`SELECT id, merchant_id, merchant_no, merchant_name, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, password, display_name, role_code, has_all_categories, email, phone, wechat, region, address, status
		FROM merchant_users
		WHERE status = 'active' AND username = ?
		LIMIT 1`, account).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.Password, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 解密联系人字段
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	return &user, nil
}

// getMerchantUserProfile 按用户主键 id 加载用户（一用户一商户模型，id 为唯一主体）。
func (a *app) getMerchantUserProfile(userID string) (*merchantUser, error) {
	var user merchantUser
	err := a.db.QueryRow(`SELECT id, merchant_id, merchant_no, merchant_name, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, display_name, role_code, has_all_categories, email, phone, wechat, region, address, status
		FROM merchant_users WHERE id = ? LIMIT 1`, userID).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 解密联系人字段
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	return &user, nil
}

// findMerchantUserByMerchantID 按 merchant_id 定位用户（用户=商户=店铺集合，
// merchant_id 为商户 id，一用户唯一对应；用于兼容上游传 merchant_id 语义的场景）。
func (a *app) findMerchantUserByMerchantID(merchantID string) (*merchantUser, error) {
	var user merchantUser
	err := a.db.QueryRow(`SELECT id, merchant_id, merchant_no, merchant_name, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, display_name, role_code, has_all_categories, email, phone, wechat, region, address, status
		FROM merchant_users WHERE merchant_id = ? LIMIT 1`, merchantID).
		Scan(&user.ID, &user.MerchantID, &user.MerchantNo, &user.MerchantName, &user.MerchantStatus, &user.ContactName, &user.ContactPhone, &user.PrimaryShopID, &user.PrimaryShopName, &user.Username, &user.DisplayName, &user.RoleCode, &user.HasAllCategories, &user.Email, &user.Phone, &user.Wechat, &user.Region, &user.Address, &user.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user.ContactName = decryptField(user.ContactName)
	user.ContactPhone = decryptField(user.ContactPhone)
	user.Email = decryptField(user.Email)
	user.Phone = decryptField(user.Phone)
	user.Wechat = decryptField(user.Wechat)
	return &user, nil
}

// updateMerchantUserProfile 更新用户资料，联系人字段加密后存储。
// shopName 非空时同步更新 shops 表和 merchant_users.primary_shop_name。
func (a *app) updateMerchantUserProfile(userID string, shopName, contactName, contactPhone, email, phone, wechat, region, address string) error {
	now := time.Now().UTC()

	// 更新 merchant_users 表
	_, err := a.db.Exec(`UPDATE merchant_users
		SET contact_name = ?, contact_phone = ?, email = ?, phone = ?, wechat = ?, region = ?, address = ?, updated_at = ?
		WHERE id = ?`,
		encryptField(contactName),
		encryptField(contactPhone),
		encryptField(email),
		encryptField(phone),
		encryptField(wechat),
		region,
		address,
		now,
		userID)
	if err != nil {
		return err
	}

	// 同步更新店铺名称（shops 表 + merchant_users.primary_shop_name）
	if shopName != "" {
		var primaryShopID string
		_ = a.db.QueryRow(`SELECT primary_shop_id FROM merchant_users WHERE id = ? LIMIT 1`, userID).Scan(&primaryShopID)
		if primaryShopID != "" {
			_, _ = a.db.Exec(`UPDATE shops SET shop_name = ?, updated_at = ? WHERE id = ?`, shopName, now, primaryShopID)
		}
		_, _ = a.db.Exec(`UPDATE merchant_users SET primary_shop_name = ?, updated_at = ? WHERE id = ?`, shopName, now, userID)
	}

	return nil
}

// changeMerchantUserPassword 修改用户密码（验证旧密码 + 哈希新密码）
func (a *app) changeMerchantUserPassword(userID, oldPassword, newPassword string) (bool, error) {
	var storedPassword string
	err := a.db.QueryRow(`SELECT password FROM merchant_users WHERE id = ? LIMIT 1`, userID).Scan(&storedPassword)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// 验证旧密码
	matched, _, err := a.verifyPasswordAndUpgrade("merchant_users", userID, storedPassword, oldPassword)
	if err != nil {
		return false, err
	}
	if !matched {
		return false, nil
	}
	// 哈希新密码
	newHash, err := hashPassword(newPassword)
	if err != nil {
		return false, err
	}
	_, err = a.db.Exec(`UPDATE merchant_users SET password = ?, updated_at = ? WHERE id = ?`, newHash, time.Now().UTC(), userID)
	if err != nil {
		return false, err
	}
	return true, nil
}

// getMerchantNotificationSettings 获取用户通知偏好设置
func (a *app) getMerchantNotificationSettings(userID string) (json.RawMessage, error) {
	var settings json.RawMessage
	err := a.db.QueryRow(`SELECT settings FROM merchant_user_settings WHERE user_id = ? LIMIT 1`, userID).Scan(&settings)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return settings, nil
}

// upsertMerchantNotificationSettings 新增或更新用户通知偏好
func (a *app) upsertMerchantNotificationSettings(userID string, settings json.RawMessage) error {
	now := time.Now().UTC()
	// 先尝试 UPDATE
	result, err := a.db.Exec(`UPDATE merchant_user_settings SET settings = ?, updated_at = ? WHERE user_id = ?`, settings, now, userID)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows > 0 {
		return nil
	}
	// 不存在则 INSERT
	id, err := randomToken(16)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO merchant_user_settings (id, user_id, settings, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		id, userID, settings, now, now)
	return err
}

func (a *app) createPasswordResetToken(subjectType, userID string, expiresAt time.Time) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	idToken, err := randomToken(10)
	if err != nil {
		return "", err
	}
	id := "prt_" + idToken
	if _, err := a.db.Exec(`UPDATE password_reset_tokens SET used_at = ? WHERE subject_type = ? AND user_id = ? AND used_at IS NULL`, now, subjectType, userID); err != nil {
		return "", err
	}
	_, err = a.db.Exec(`INSERT INTO password_reset_tokens (id, subject_type, user_id, token, expires_at, used_at, created_at)
		VALUES (?, ?, ?, ?, ?, NULL, ?)`, id, subjectType, userID, token, expiresAt.UTC(), now)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (a *app) resetMerchantPasswordByToken(token, newPassword string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var recordID string
	var userID string
	var expiresAt time.Time
	var usedAt sql.NullTime
	err = tx.QueryRow(`SELECT id, user_id, expires_at, used_at
		FROM password_reset_tokens
		WHERE subject_type = 'merchant_user' AND token = ?
		LIMIT 1`, token).
		Scan(&recordID, &userID, &expiresAt, &usedAt)
	if err == sql.ErrNoRows {
		return errors.New("invalid reset token")
	}
	if err != nil {
		return err
	}
	if usedAt.Valid {
		return errors.New("reset token already used")
	}
	if expiresAt.Before(time.Now().UTC()) {
		_, _ = tx.Exec(`UPDATE password_reset_tokens SET used_at = ? WHERE id = ?`, time.Now().UTC(), recordID)
		return errors.New("reset token expired")
	}
	hashed, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE merchant_users SET password = ?, updated_at = ? WHERE id = ?`, hashed, now, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE password_reset_tokens SET used_at = ? WHERE id = ?`, now, recordID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE merchant_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) listAdminUsers() ([]adminUserListItem, error) {
	rows, err := a.db.Query(`SELECT id, username, name, role, email, phone, created_at, updated_at
		FROM admin_users
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]adminUserListItem, 0)
	for rows.Next() {
		var item adminUserListItem
		var createdAt time.Time
		var updatedAt time.Time
		if err := rows.Scan(&item.ID, &item.Username, &item.Name, &item.Role, &item.Email, &item.Phone, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		result = append(result, item)
	}
	return result, rows.Err()
}

func (a *app) countAdminUsersByRole(role string) (int, error) {
	var count int
	err := a.db.QueryRow(`SELECT COUNT(1) FROM admin_users WHERE role = ?`, normalizeAdminRole(role)).Scan(&count)
	return count, err
}

func (a *app) createAdminUserRecord(username, password, name, role, email, phone string) (*adminUserListItem, error) {
	hashed, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	idToken, err := randomToken(10)
	if err != nil {
		return nil, err
	}
	id := "admin_" + idToken
	now := time.Now().UTC()
	role = normalizeAdminRole(role)
	if _, err := a.db.Exec(`INSERT INTO admin_users (id, username, password, name, role, email, phone, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, username, hashed, name, role, email, phone, now, now); err != nil {
		return nil, err
	}
	return &adminUserListItem{
		ID:        id,
		Username:  username,
		Name:      name,
		Role:      role,
		Email:     email,
		Phone:     phone,
		CreatedAt: now.Format("2006-01-02 15:04:05"),
		UpdatedAt: now.Format("2006-01-02 15:04:05"),
	}, nil
}

func (a *app) updateAdminUserRecord(id, name, role, email, phone string, password *string) (*adminUserListItem, error) {
	now := time.Now().UTC()
	if password != nil {
		hashed, err := hashPassword(*password)
		if err != nil {
			return nil, err
		}
		result, err := a.db.Exec(`UPDATE admin_users
			SET password = ?, name = ?, role = ?, email = ?, phone = ?, updated_at = ?
			WHERE id = ?`,
			hashed, name, normalizeAdminRole(role), email, phone, now, id)
		if err != nil {
			return nil, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if affected == 0 {
			return nil, sql.ErrNoRows
		}
		if _, err := a.db.Exec(`UPDATE admin_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, id); err != nil {
			return nil, err
		}
	} else {
		result, err := a.db.Exec(`UPDATE admin_users
			SET name = ?, role = ?, email = ?, phone = ?, updated_at = ?
			WHERE id = ?`,
			name, normalizeAdminRole(role), email, phone, now, id)
		if err != nil {
			return nil, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if affected == 0 {
			return nil, sql.ErrNoRows
		}
	}
	var item adminUserListItem
	var createdAt time.Time
	var updatedAt time.Time
	err := a.db.QueryRow(`SELECT id, username, name, role, email, phone, created_at, updated_at
		FROM admin_users
		WHERE id = ?
		LIMIT 1`, id).
		Scan(&item.ID, &item.Username, &item.Name, &item.Role, &item.Email, &item.Phone, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) updateAdminUserProfile(id, name, email, phone string) (*adminUser, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE admin_users SET name = ?, email = ?, phone = ?, updated_at = ? WHERE id = ?`,
		name, email, phone, now, id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findAdminUserByID(id)
}

func (a *app) changeAdminPassword(userID, currentPassword, newPassword, keepToken string) error {
	user, err := a.findAdminUserByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return sql.ErrNoRows
	}
	matched, _, err := a.verifyPasswordAndUpgrade("admin_users", user.ID, user.Password, currentPassword)
	if err != nil {
		return err
	}
	if !matched {
		return errors.New("invalid current password")
	}
	hashed, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := a.db.Exec(`UPDATE admin_users SET password = ?, updated_at = ? WHERE id = ?`, hashed, now, userID); err != nil {
		return err
	}
	if keepToken != "" {
		_, err = a.db.Exec(`UPDATE admin_sessions SET revoked_at = ? WHERE user_id = ? AND token <> ? AND revoked_at IS NULL`, now, userID, keepToken)
		return err
	}
	_, err = a.db.Exec(`UPDATE admin_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID)
	return err
}

func (a *app) createAdminAuditLog(item adminAuditLogItem) error {
	idToken, err := randomToken(10)
	if err != nil {
		return err
	}
	item.ID = "aal_" + idToken
	detailJSON := "{}"
	if item.Detail != nil {
		raw, err := json.Marshal(item.Detail)
		if err != nil {
			return err
		}
		detailJSON = string(raw)
	}
	_, err = a.db.Exec(`INSERT INTO admin_audit_logs (id, actor_user_id, actor_username, actor_role, action, target_type, target_id, summary, detail_json, ip_address, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ActorUserID, item.ActorUsername, item.ActorRole, item.Action, item.TargetType, item.TargetID, item.Summary, detailJSON,
		item.IPAddress, item.UserAgent, time.Now().UTC())
	return err
}

func (a *app) listAdminAuditLogs(action, actorUserID, targetType string) ([]adminAuditLogItem, error) {
	query := `SELECT id, actor_user_id, actor_username, actor_role, action, target_type, target_id, summary, detail_json, ip_address, user_agent, created_at
		FROM admin_audit_logs WHERE 1=1`
	args := make([]interface{}, 0, 3)
	if action != "" {
		query += " AND action = ?"
		args = append(args, action)
	}
	if actorUserID != "" {
		query += " AND actor_user_id = ?"
		args = append(args, actorUserID)
	}
	if targetType != "" {
		query += " AND target_type = ?"
		args = append(args, targetType)
	}
	query += " ORDER BY created_at DESC LIMIT 200"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]adminAuditLogItem, 0)
	for rows.Next() {
		var item adminAuditLogItem
		var createdAt time.Time
		var detailRaw sql.NullString
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.ActorUsername, &item.ActorRole, &item.Action, &item.TargetType, &item.TargetID, &item.Summary, &detailRaw, &item.IPAddress, &item.UserAgent, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		if detailRaw.Valid && strings.TrimSpace(detailRaw.String) != "" {
			detail := make(map[string]interface{})
			if err := json.Unmarshal([]byte(detailRaw.String), &detail); err == nil && len(detail) > 0 {
				item.Detail = detail
			}
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (a *app) listAdminAuditLogsByTarget(action, actorUserID, targetType, targetID string, limit int) ([]adminAuditLogItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `SELECT id, actor_user_id, actor_username, actor_role, action, target_type, target_id, summary, detail_json, ip_address, user_agent, created_at
		FROM admin_audit_logs WHERE 1=1`
	args := make([]interface{}, 0, 5)
	if action != "" {
		query += " AND action = ?"
		args = append(args, action)
	}
	if actorUserID != "" {
		query += " AND actor_user_id = ?"
		args = append(args, actorUserID)
	}
	if targetType != "" {
		query += " AND target_type = ?"
		args = append(args, targetType)
	}
	if targetID != "" {
		query += " AND target_id = ?"
		args = append(args, targetID)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]adminAuditLogItem, 0)
	for rows.Next() {
		var item adminAuditLogItem
		var createdAt time.Time
		var detailRaw sql.NullString
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.ActorUsername, &item.ActorRole, &item.Action, &item.TargetType, &item.TargetID, &item.Summary, &detailRaw, &item.IPAddress, &item.UserAgent, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		if detailRaw.Valid && strings.TrimSpace(detailRaw.String) != "" {
			detail := make(map[string]interface{})
			if err := json.Unmarshal([]byte(detailRaw.String), &detail); err == nil && len(detail) > 0 {
				item.Detail = detail
			}
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (a *app) listAdminAuditLogsByTargetPaged(action, actorUserID, actorKeyword, targetType, targetID, startAt, endAt string, page, pageSize int) ([]adminAuditLogItem, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	where := " WHERE 1=1"
	args := make([]interface{}, 0, 8)
	if action != "" {
		where += " AND action = ?"
		args = append(args, action)
	}
	if actorUserID != "" {
		where += " AND actor_user_id = ?"
		args = append(args, actorUserID)
	}
	if actorKeyword != "" {
		where += " AND (actor_username LIKE ? OR actor_role LIKE ?)"
		like := "%" + actorKeyword + "%"
		args = append(args, like, like)
	}
	if targetType != "" {
		where += " AND target_type = ?"
		args = append(args, targetType)
	}
	if targetID != "" {
		where += " AND target_id = ?"
		args = append(args, targetID)
	}
	if startAt != "" {
		where += " AND created_at >= ?"
		args = append(args, startAt)
	}
	if endAt != "" {
		where += " AND created_at <= ?"
		args = append(args, endAt)
	}
	var total int
	countQuery := `SELECT COUNT(1) FROM admin_audit_logs` + where
	if err := a.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	query := `SELECT id, actor_user_id, actor_username, actor_role, action, target_type, target_id, summary, detail_json, ip_address, user_agent, created_at
		FROM admin_audit_logs` + where + ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]interface{}{}, args...), pageSize, offset)
	rows, err := a.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result := make([]adminAuditLogItem, 0)
	for rows.Next() {
		var item adminAuditLogItem
		var createdAt time.Time
		var detailRaw sql.NullString
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.ActorUsername, &item.ActorRole, &item.Action, &item.TargetType, &item.TargetID, &item.Summary, &detailRaw, &item.IPAddress, &item.UserAgent, &createdAt); err != nil {
			return nil, 0, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		if detailRaw.Valid && strings.TrimSpace(detailRaw.String) != "" {
			detail := make(map[string]interface{})
			if err := json.Unmarshal([]byte(detailRaw.String), &detail); err == nil && len(detail) > 0 {
				item.Detail = detail
			}
		}
		result = append(result, item)
	}
	return result, total, rows.Err()
}

func (a *app) listAdminSessionsByUserID(userID string) ([]adminSessionRecord, error) {
	rows, err := a.db.Query(`SELECT token, user_id, expires_at, refresh_expires_at, revoked_at, created_at
		FROM admin_sessions
		WHERE user_id = ?
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]adminSessionRecord, 0)
	for rows.Next() {
		var item adminSessionRecord
		if err := rows.Scan(&item.Token, &item.UserID, &item.ExpiresAt, &item.RefreshExpiresAt, &item.RevokedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (a *app) revokeAdminSessionByExternalID(userID, externalID string) (bool, error) {
	records, err := a.listAdminSessionsByUserID(userID)
	if err != nil {
		return false, err
	}
	for _, record := range records {
		if adminSessionExternalID(record.Token) != externalID {
			continue
		}
		_, err := a.db.Exec(`UPDATE admin_sessions SET revoked_at = ? WHERE token = ? AND revoked_at IS NULL`, time.Now().UTC(), record.Token)
		return true, err
	}
	return false, nil
}

func (a *app) listTickets(status, priority, assignee, shopID, keyword string) ([]ticketListItem, ticketFilterOptions, error) {
	query := `SELECT id, ticket_no, shop_id, title, merchant_name, priority, status, assignee_name FROM tickets WHERE 1=1`
	args := make([]interface{}, 0, 5)
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if priority != "" {
		query += " AND priority = ?"
		args = append(args, priority)
	}
	if assignee != "" {
		query += " AND assignee_name = ?"
		args = append(args, assignee)
	}
	if shopID != "" {
		query += " AND shop_id = ?"
		args = append(args, shopID)
	}
	if keyword != "" {
		query += " AND (ticket_no LIKE ? OR title LIKE ? OR merchant_name LIKE ?)"
		like := "%" + keyword + "%"
		args = append(args, like, like, like)
	}
	query += " ORDER BY updated_at DESC, created_at DESC"

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, ticketFilterOptions{}, err
	}
	defer rows.Close()

	result := make([]ticketListItem, 0)
	for rows.Next() {
		var item ticketListItem
		if err := rows.Scan(&item.ID, &item.TicketNo, &item.ShopID, &item.Title, &item.MerchantName, &item.Priority, &item.Status, &item.AssigneeName); err != nil {
			return nil, ticketFilterOptions{}, err
		}
		result = append(result, item)
	}

	options, err := a.loadTicketFilterOptions()
	if err != nil {
		return nil, ticketFilterOptions{}, err
	}
	return result, options, nil
}

func (a *app) listMerchantTickets(user *merchantUser, status, shopID, keyword string) ([]ticketListItem, error) {
	query := `SELECT id, ticket_no, shop_id, title, merchant_name, priority, status, assignee_name
		FROM tickets WHERE merchant_id = ?`
	args := []interface{}{user.MerchantID}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" {
		query += ` AND creator_user_id = ?`
		args = append(args, user.ID)
	}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if shopID != "" {
		query += ` AND shop_id = ?`
		args = append(args, shopID)
	}
	if keyword != "" {
		query += ` AND (ticket_no LIKE ? OR title LIKE ? OR merchant_name LIKE ?)`
		like := "%" + keyword + "%"
		args = append(args, like, like, like)
	}
	query += ` ORDER BY updated_at DESC, created_at DESC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketListItem, 0)
	for rows.Next() {
		var item ticketListItem
		if err := rows.Scan(&item.ID, &item.TicketNo, &item.ShopID, &item.Title, &item.MerchantName, &item.Priority, &item.Status, &item.AssigneeName); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) getMerchantTicket(id string, user *merchantUser) (*ticketRecord, error) {
	var merchantID, creatorUserID string
	err := a.db.QueryRow(`SELECT merchant_id, creator_user_id FROM tickets WHERE id = ? LIMIT 1`, id).Scan(&merchantID, &creatorUserID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if merchantID != user.MerchantID {
		return nil, nil
	}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" && creatorUserID != user.ID {
		return nil, nil
	}
	return a.getTicket(id)
}

func normalizeAttachmentIDs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func detectMimeTypeByName(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".heic":
		return "image/heic"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".log", ".md":
		return "text/plain; charset=utf-8"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".json":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}

func derivePreviewPath(ext, storagePath string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".webp", ".tif", ".tiff", ".heic", ".pdf", ".txt", ".log", ".csv", ".md", ".json":
		return storagePath
	default:
		return ""
	}
}

func derivePreviewURL(fileID, ext, clientType string) string {
	if derivePreviewPath(ext, "x") == "" {
		return ""
	}
	if clientType == "admin" {
		return "/api/admin/files/" + fileID + "/preview"
	}
	return "/api/files/" + fileID + "/preview"
}

func (a *app) createMerchantTicket(input merchantTicketCreateInput) (map[string]string, error) {
	now := time.Now().UTC()
	ticketID := fmt.Sprintf("ticket-%d", now.UnixNano())
	ticketNo := "TK" + now.Format("20060102150405")
	input.Attachments = normalizeAttachmentIDs(input.Attachments)
	attachmentsJSON, err := json.Marshal(input.Attachments)
	if err != nil {
		return nil, err
	}
	sla := ticketSLA{
		FirstResponse:       "30 分钟",
		FirstResponseRemain: "等待受理",
		ResolveDeadline:     "24 小时",
		CurrentRisk:         "已进入待受理队列",
	}
	slaJSON, err := json.Marshal(sla)
	if err != nil {
		return nil, err
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`INSERT INTO tickets (
		id, ticket_no, merchant_id, shop_id, title, merchant_name, creator_name, creator_user_id, ticket_type, priority, status, assignee_name,
		description, contact_phone, source_client, is_business_blocked, reopen_count, urge_count,
		attachments_json, sla_json, internal_note_draft, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ticketID, ticketNo, input.MerchantID, input.ShopID, input.Title, input.MerchantName, input.CreatorName, input.CreatorUserID, input.TicketType, input.Priority, "待受理", "未分派",
		input.Description, input.ContactPhone, input.SourceClient, input.IsBusinessBlocked, 0, 0,
		string(attachmentsJSON), string(slaJSON), "", now, now)
	if err != nil {
		return nil, err
	}
	if err := prependTimelineTx(tx, ticketID, input.CreatorName+" 提交了新工单。", now); err != nil {
		return nil, err
	}
	if err := a.bindFileAssetsTx(tx, input.Attachments, input.MerchantID, input.CreatorUserID, input.ShopID, "ticket", "ticket", ticketID, "ticket_attachment"); err != nil {
		return nil, err
	}
	initialMessageID := fmt.Sprintf("%s-msg-%d", ticketID, now.UnixNano())
	if err := insertTicketMessageTx(tx, initialMessageID, ticketID, input.CreatorName, "merchant", "user_comment", input.Description, input.Attachments, true, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"id": ticketID, "ticketNo": ticketNo, "status": "待受理"}, nil
}

func (a *app) saveMerchantTicketDraft(ticketID string, user *merchantUser, title, description string) (map[string]string, error) {
	query := `UPDATE tickets SET title = COALESCE(NULLIF(?, ''), title), description = COALESCE(NULLIF(?, ''), description), updated_at = ?
		WHERE id = ? AND merchant_id = ?`
	args := []interface{}{title, description, time.Now().UTC(), ticketID, user.MerchantID}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" {
		query += ` AND creator_user_id = ?`
		args = append(args, user.ID)
	}
	result, err := a.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return map[string]string{"id": ticketID, "status": "草稿已保存"}, nil
}

func (a *app) addMerchantTicketMessage(ticketID string, user *merchantUser, content string, attachments []string) (*ticketMessage, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentStatus, assigneeName, creatorUserID, merchantID, shopID string
	err = tx.QueryRow(`SELECT status, assignee_name, creator_user_id, merchant_id, shop_id FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&currentStatus, &assigneeName, &creatorUserID, &merchantID, &shopID)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if merchantID != user.MerchantID {
		return nil, sql.ErrNoRows
	}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" && creatorUserID != user.ID {
		return nil, sql.ErrNoRows
	}

	now := time.Now().UTC()
	attachments = normalizeAttachmentIDs(attachments)
	message := &ticketMessage{
		ID:              fmt.Sprintf("%s-msg-%d", ticketID, now.UnixNano()),
		SenderType:      "merchant",
		SenderName:      user.DisplayName,
		MessageType:     "user_comment",
		Content:         content,
		Attachments:     attachments,
		AttachmentFiles: nil,
		IsPublic:        true,
		CreatedAt:       now.Format("2006-01-02 15:04"),
	}
	if err := insertTicketMessageTx(tx, message.ID, ticketID, user.DisplayName, "merchant", "user_comment", content, attachments, true, now); err != nil {
		return nil, err
	}
	if err := a.bindFileAssetsTx(tx, attachments, user.MerchantID, user.ID, shopID, "ticket", "ticket", ticketID, "message_attachment"); err != nil {
		return nil, err
	}

	nextStatus := ""
	if currentStatus == "待用户补充" {
		nextStatus = "处理中"
		if assigneeName == "" || assigneeName == "未分派" {
			nextStatus = "已受理"
		}
		if err := ensureTicketTransition(currentStatus, nextStatus, "merchant"); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, nextStatus, now, ticketID); err != nil {
			return nil, err
		}
		if err := a.insertTicketStatusLogTx(tx, ticketID, currentStatus, nextStatus, user.DisplayName, "用户补充资料后自动恢复处理", now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE tickets SET updated_at = ?, urge_count = urge_count WHERE id = ?`, now, ticketID); err != nil {
		return nil, err
	}
	timelineText := user.DisplayName + " 补充了工单说明。"
	if nextStatus != "" {
		timelineText += " 状态自动切换为「" + nextStatus + "」。"
	}
	if err := prependTimelineTx(tx, ticketID, timelineText, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return message, nil
}

func (a *app) confirmMerchantTicket(ticketID string, user *merchantUser, reason string) (map[string]string, error) {
	if err := a.transitionTicketForMerchant(ticketID, user, "已解决", fallbackText(reason, "用户确认问题已解决"), "用户确认解决"); err != nil {
		return nil, err
	}
	return map[string]string{"status": "已解决", "confirmedBy": user.DisplayName}, nil
}

func (a *app) reopenMerchantTicket(ticketID string, user *merchantUser, reason string) (map[string]string, error) {
	if err := a.transitionTicketForMerchant(ticketID, user, "已重开", fallbackText(reason, "用户申请重开工单"), "用户申请重开工单"); err != nil {
		return nil, err
	}
	return map[string]string{"status": "已重开", "reopenedBy": user.DisplayName}, nil
}

func (a *app) urgeMerchantTicket(ticketID string, user *merchantUser, reason string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentStatus, creatorUserID, merchantID string
	err = tx.QueryRow(`SELECT status, creator_user_id, merchant_id FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&currentStatus, &creatorUserID, &merchantID)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if merchantID != user.MerchantID {
		return nil, sql.ErrNoRows
	}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" && creatorUserID != user.ID {
		return nil, sql.ErrNoRows
	}
	if currentStatus == "已关闭" {
		return nil, fmt.Errorf("已关闭工单不可催办")
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE tickets SET urge_count = urge_count + 1, updated_at = ? WHERE id = ?`, now, ticketID); err != nil {
		return nil, err
	}
	messageID := fmt.Sprintf("%s-msg-%d", ticketID, now.UnixNano())
	if err := insertTicketMessageTx(tx, messageID, ticketID, user.DisplayName, "merchant", "system_event", "用户发起催办："+fallbackText(reason, "请尽快处理"), nil, true, now); err != nil {
		return nil, err
	}
	if err := prependTimelineTx(tx, ticketID, user.DisplayName+" 发起了催办。", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"status": currentStatus, "urgedBy": user.DisplayName}, nil
}

func (a *app) loadTicketFilterOptions() (ticketFilterOptions, error) {
	return ticketFilterOptions{
		Statuses:   a.collectDistinctValues("tickets", "status"),
		Priorities: a.collectDistinctValues("tickets", "priority"),
		Assignees:  a.collectDistinctValues("tickets", "assignee_name"),
	}, nil
}

func (a *app) collectDistinctValues(table, column string) []string {
	query := fmt.Sprintf("SELECT DISTINCT %s FROM %s WHERE %s <> '' ORDER BY %s", column, table, column, column)
	rows, err := a.db.Query(query)
	if err != nil {
		return []string{}
	}
	defer rows.Close()

	values := make([]string, 0)
	for rows.Next() {
		var value string
		if scanErr := rows.Scan(&value); scanErr == nil {
			values = append(values, value)
		}
	}
	return values
}

func (a *app) getTicket(id string) (*ticketRecord, error) {
	var (
		ticket          ticketRecord
		attachmentsJSON string
		slaJSON         string
	)

	err := a.db.QueryRow(`SELECT id, ticket_no, shop_id, title, merchant_name, priority, status, assignee_name, description, attachments_json, sla_json, internal_note_draft
		FROM tickets WHERE id = ? LIMIT 1`, id).
		Scan(&ticket.ID, &ticket.TicketNo, &ticket.ShopID, &ticket.Title, &ticket.MerchantName, &ticket.Priority, &ticket.Status, &ticket.AssigneeName,
			&ticket.Description, &attachmentsJSON, &slaJSON, &ticket.InternalNoteDraft)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal([]byte(attachmentsJSON), &ticket.Attachments); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(slaJSON), &ticket.SLA); err != nil {
		return nil, err
	}

	ticket.Timeline, err = a.loadTicketTimeline(id)
	if err != nil {
		return nil, err
	}
	ticket.InternalNotes, err = a.loadTicketNotes(id)
	if err != nil {
		return nil, err
	}
	ticket.PublicReplies, err = a.loadTicketMessages(id, true)
	if err != nil {
		return nil, err
	}
	ticket.AssignLogs, err = a.loadTicketAssignLogs(id)
	if err != nil {
		return nil, err
	}
	ticket.StatusLogs, err = a.loadTicketStatusLogs(id)
	if err != nil {
		return nil, err
	}
	return &ticket, nil
}

func isAllowedUploadExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".tif", ".tiff", ".heic", ".mp4", ".mov", ".pdf", ".txt", ".log", ".md", ".json", ".docx", ".doc", ".xlsx", ".xls", ".xlsm", ".xlsb", ".ods", ".csv", ".zip":
		return true
	default:
		return false
	}
}

func (a *app) createMerchantFileAsset(user *merchantUser, upload fileUploadInput, file multipart.File, header *multipart.FileHeader) (*fileAssetRecord, error) {
	if upload.IsInternalOnly {
		return nil, fmt.Errorf("merchant upload does not support internal-only files")
	}
	upload.ShopID = strings.TrimSpace(upload.ShopID)
	if err := a.validateMerchantShopAccess(user, upload.ShopID); err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !isAllowedUploadExt(ext) {
		return nil, fmt.Errorf("unsupported file extension")
	}
	if header.Size <= 0 {
		return nil, fmt.Errorf("empty file is not allowed")
	}
	if header.Size > 200*1024*1024 {
		return nil, fmt.Errorf("file too large")
	}

	now := time.Now().UTC()
	fileID := fmt.Sprintf("file-%d", now.UnixNano())
	fileCode := "FILE" + now.Format("20060102150405")
	storedName := fileID + ext
	objectKey := filepath.ToSlash(filepath.Join(
		"dev",
		fallbackText(upload.BizModule, "ticket"),
		user.MerchantID,
		now.Format("2006"),
		now.Format("01"),
		now.Format("02"),
		fileID,
		storedName,
	))
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = detectMimeTypeByName(header.Filename)
	}
	storagePath, err := a.fileStore.PutObject(context.Background(), objectKey, mimeType, file, header.Size)
	if err != nil {
		return nil, err
	}
	record := &fileAssetRecord{
		ID:               fileID,
		FileCode:         fileCode,
		MerchantID:       user.MerchantID,
		ShopID:           upload.ShopID,
		BizModule:        fallbackText(upload.BizModule, "ticket"),
		BizType:          strings.TrimSpace(upload.BizType),
		BizID:            strings.TrimSpace(upload.BizID),
		UploaderUserID:   user.ID,
		UploaderName:     user.DisplayName,
		OriginalFileName: header.Filename,
		StoredFileName:   storedName,
		FileExt:          ext,
		MimeType:         mimeType,
		FileSize:         header.Size,
		StorageProvider:  a.fileStore.ProviderName(),
		StoragePath:      storagePath,
		PreviewPath:      derivePreviewPath(ext, storagePath),
		Status:           "available",
		Visibility:       fallbackText(upload.Visibility, "merchant"),
		IsInternalOnly:   false,
		DownloadURL:      "/api/files/" + fileID + "/download",
		PreviewURL:       derivePreviewURL(fileID, ext, "merchant"),
		CreatedAt:        now.Format("2006-01-02 15:04"),
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO file_assets (
		id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, uploader_user_id, uploader_name,
		original_file_name, stored_file_name, file_ext, mime_type, file_size, storage_provider, storage_path,
		preview_path, cover_path, status, visibility, is_internal_only, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ID, record.FileCode, record.MerchantID, record.ShopID, record.BizModule, record.BizType, record.BizID, record.UploaderUserID, record.UploaderName,
		record.OriginalFileName, record.StoredFileName, record.FileExt, record.MimeType, record.FileSize, record.StorageProvider, record.StoragePath,
		record.PreviewPath, record.CoverPath, record.Status, record.Visibility, record.IsInternalOnly, now, now); err != nil {
		return nil, err
	}
	if record.BizID != "" {
		if err := a.insertFileRelationTx(tx, record.ID, record.BizModule, fallbackText(record.BizType, "upload"), record.BizID, fallbackText(upload.RelationRole, "uploaded_file"), now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return record, nil
}

func (a *app) insertFileRelationTx(tx *sql.Tx, fileID, bizModule, bizType, bizID, relationRole string, createdAt time.Time) error {
	if strings.TrimSpace(fileID) == "" || strings.TrimSpace(bizID) == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT IGNORE INTO file_asset_relations (id, file_id, biz_module, biz_type, biz_id, relation_role, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("far-%d", time.Now().UnixNano()), fileID, bizModule, bizType, bizID, relationRole, createdAt)
	return err
}

func (a *app) bindFileAssetsTx(tx *sql.Tx, fileIDs []string, merchantID, userID, shopID, bizModule, bizType, bizID, relationRole string) error {
	for _, fileID := range normalizeAttachmentIDs(fileIDs) {
		var ownerMerchantID string
		var currentShopID string
		err := tx.QueryRow(`SELECT merchant_id, shop_id FROM file_assets WHERE id = ? AND status = 'available' LIMIT 1`, fileID).Scan(&ownerMerchantID, &currentShopID)
		if err == sql.ErrNoRows {
			return fmt.Errorf("attachment %s not found", fileID)
		}
		if err != nil {
			return err
		}
		if ownerMerchantID != merchantID {
			return fmt.Errorf("attachment %s does not belong to current merchant", fileID)
		}
		resolvedShopID := currentShopID
		if strings.TrimSpace(shopID) != "" {
			if strings.TrimSpace(currentShopID) != "" && strings.TrimSpace(currentShopID) != strings.TrimSpace(shopID) {
				return fmt.Errorf("attachment %s belongs to another shop", fileID)
			}
			resolvedShopID = strings.TrimSpace(shopID)
		}
		if _, err := tx.Exec(`UPDATE file_assets SET shop_id = ?, biz_module = ?, biz_type = ?, biz_id = ?, updated_at = ? WHERE id = ?`,
			resolvedShopID, bizModule, bizType, bizID, time.Now().UTC(), fileID); err != nil {
			return err
		}
		if err := a.insertFileRelationTx(tx, fileID, bizModule, bizType, bizID, relationRole, time.Now().UTC()); err != nil {
			return err
		}
		_ = userID
	}
	return nil
}

func scanFileAsset(row *sql.Row) (*fileAssetRecord, error) {
	var (
		item      fileAssetRecord
		shopID    string
		createdAt time.Time
	)
	err := row.Scan(
		&item.ID, &item.FileCode, &item.MerchantID, &shopID, &item.BizModule, &item.BizType, &item.BizID, &item.UploaderUserID, &item.UploaderName,
		&item.OriginalFileName, &item.StoredFileName, &item.FileExt, &item.MimeType, &item.FileSize, &item.StorageProvider, &item.StoragePath,
		&item.PreviewPath, &item.CoverPath, &item.Status, &item.Visibility, &item.IsInternalOnly, &createdAt,
	)
	if err != nil {
		return nil, err
	}
	item.ShopID = strings.TrimSpace(shopID)
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
	return &item, nil
}

func (a *app) getMerchantFileAsset(id string, user *merchantUser) (*fileAssetRecord, error) {
	item, err := scanFileAsset(a.db.QueryRow(`SELECT id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, uploader_user_id, uploader_name,
		original_file_name, stored_file_name, file_ext, mime_type, file_size, storage_provider, storage_path,
		preview_path, cover_path, status, visibility, is_internal_only, created_at
		FROM file_assets WHERE id = ? LIMIT 1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if item.MerchantID != user.MerchantID || item.IsInternalOnly || item.Status != "available" {
		return nil, nil
	}
	item.DownloadURL = "/api/files/" + item.ID + "/download"
	item.PreviewURL = derivePreviewURL(item.ID, item.FileExt, "merchant")
	return item, nil
}

func (a *app) getAdminFileAsset(id string) (*fileAssetRecord, error) {
	item, err := scanFileAsset(a.db.QueryRow(`SELECT id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, uploader_user_id, uploader_name,
		original_file_name, stored_file_name, file_ext, mime_type, file_size, storage_provider, storage_path,
		preview_path, cover_path, status, visibility, is_internal_only, created_at
		FROM file_assets WHERE id = ? LIMIT 1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.DownloadURL = "/api/admin/files/" + item.ID + "/download"
	item.PreviewURL = derivePreviewURL(item.ID, item.FileExt, "admin")
	return item, nil
}

func buildFileAssetPlaceholders(count int) string {
	if count <= 0 {
		return ""
	}
	parts := make([]string, count)
	for i := 0; i < count; i++ {
		parts[i] = "?"
	}
	return strings.Join(parts, ",")
}

func (a *app) loadFileAssetsByIDs(ids []string, clientType string) ([]fileAssetRecord, error) {
	ids = normalizeAttachmentIDs(ids)
	if len(ids) == 0 {
		return []fileAssetRecord{}, nil
	}
	args := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	query := fmt.Sprintf(`SELECT id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, uploader_user_id, uploader_name,
		original_file_name, stored_file_name, file_ext, mime_type, file_size, storage_provider, storage_path,
		preview_path, cover_path, status, visibility, is_internal_only, created_at
		FROM file_assets WHERE id IN (%s)`, buildFileAssetPlaceholders(len(ids)))
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	itemsByID := make(map[string]fileAssetRecord, len(ids))
	for rows.Next() {
		var (
			item      fileAssetRecord
			shopID    string
			createdAt time.Time
		)
		if err := rows.Scan(
			&item.ID, &item.FileCode, &item.MerchantID, &shopID, &item.BizModule, &item.BizType, &item.BizID, &item.UploaderUserID, &item.UploaderName,
			&item.OriginalFileName, &item.StoredFileName, &item.FileExt, &item.MimeType, &item.FileSize, &item.StorageProvider, &item.StoragePath,
			&item.PreviewPath, &item.CoverPath, &item.Status, &item.Visibility, &item.IsInternalOnly, &createdAt,
		); err != nil {
			return nil, err
		}
		item.ShopID = strings.TrimSpace(shopID)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		if clientType == "admin" {
			item.DownloadURL = "/api/admin/files/" + item.ID + "/download"
			item.PreviewURL = derivePreviewURL(item.ID, item.FileExt, "admin")
		} else {
			item.DownloadURL = "/api/files/" + item.ID + "/download"
			item.PreviewURL = derivePreviewURL(item.ID, item.FileExt, "merchant")
		}
		itemsByID[item.ID] = item
	}
	result := make([]fileAssetRecord, 0, len(ids))
	for _, id := range ids {
		item, ok := itemsByID[id]
		if ok {
			result = append(result, item)
		}
	}
	return result, nil
}

func (a *app) loadMerchantTicketAttachmentFiles(ids []string, user *merchantUser) ([]fileAssetRecord, error) {
	items, err := a.loadFileAssetsByIDs(ids, "merchant")
	if err != nil {
		return nil, err
	}
	result := make([]fileAssetRecord, 0, len(items))
	for _, item := range items {
		if item.MerchantID != user.MerchantID || item.IsInternalOnly || item.Status != "available" {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func (a *app) loadAdminTicketAttachmentFiles(ids []string) ([]fileAssetRecord, error) {
	items, err := a.loadFileAssetsByIDs(ids, "admin")
	if err != nil {
		return nil, err
	}
	result := make([]fileAssetRecord, 0, len(items))
	for _, item := range items {
		if item.Status != "available" {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func (a *app) recordFileAccess(fileID, userID, actionType, clientType, ip, userAgent string) error {
	_, err := a.db.Exec(`INSERT INTO file_access_logs (id, file_id, user_id, action_type, client_type, ip, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("fal-%d", time.Now().UnixNano()), fileID, userID, actionType, clientType, fallbackText(ip, ""), fallbackText(userAgent, ""), time.Now().UTC())
	return err
}

func (a *app) listAdminFiles(status, merchantID, shopID, bizModule, keyword string) ([]adminFileListItem, error) {
	query := `SELECT id, file_code, merchant_id, shop_id, biz_module, biz_type, biz_id, original_file_name, file_ext, mime_type, file_size,
		storage_provider, status, visibility, uploader_name, created_at
		FROM file_assets WHERE 1=1`
	args := make([]interface{}, 0, 5)
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if merchantID != "" {
		query += ` AND merchant_id = ?`
		args = append(args, merchantID)
	}
	if shopID != "" {
		query += ` AND shop_id = ?`
		args = append(args, shopID)
	}
	if bizModule != "" {
		query += ` AND biz_module = ?`
		args = append(args, bizModule)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query += ` AND (original_file_name LIKE ? OR file_code LIKE ? OR biz_id LIKE ? OR uploader_name LIKE ?)`
		args = append(args, like, like, like, like)
	}
	query += ` ORDER BY created_at DESC LIMIT 200`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminFileListItem, 0)
	for rows.Next() {
		var (
			item      adminFileListItem
			createdAt time.Time
		)
		if err := rows.Scan(
			&item.ID, &item.FileCode, &item.MerchantID, &item.ShopID, &item.BizModule, &item.BizType, &item.BizID, &item.OriginalFileName, &item.FileExt, &item.MimeType, &item.FileSize,
			&item.StorageProvider, &item.Status, &item.Visibility, &item.UploaderName, &createdAt,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		item.DownloadURL = "/api/admin/files/" + item.ID + "/download"
		item.PreviewURL = derivePreviewURL(item.ID, item.FileExt, "admin")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listAdminFileAccessLogs(fileID string) ([]adminFileAccessLog, error) {
	rows, err := a.db.Query(`SELECT id, user_id, action_type, client_type, ip, user_agent, created_at
		FROM file_access_logs WHERE file_id = ? ORDER BY created_at DESC LIMIT 200`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminFileAccessLog, 0)
	for rows.Next() {
		var (
			item      adminFileAccessLog
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.UserID, &item.ActionType, &item.ClientType, &item.IP, &item.UserAgent, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listAdminFileLifecycleLogs(fileID string) ([]adminFileLifecycleLog, error) {
	rows, err := a.db.Query(`SELECT id, file_id, from_status, to_status, reason, operator_name, created_at
		FROM file_lifecycle_logs WHERE file_id = ? ORDER BY created_at DESC LIMIT 200`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminFileLifecycleLog, 0)
	for rows.Next() {
		var (
			item      adminFileLifecycleLog
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.FileID, &item.FromStatus, &item.ToStatus, &item.Reason, &item.Operator, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) updateAdminFileStatus(fileID, targetStatus, reason, operator string) (map[string]string, error) {
	targetStatus = strings.TrimSpace(targetStatus)
	switch targetStatus {
	case "available", "archived", "deleted":
	default:
		return nil, fmt.Errorf("unsupported file status")
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentStatus string
	err = tx.QueryRow(`SELECT status FROM file_assets WHERE id = ? LIMIT 1`, fileID).Scan(&currentStatus)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("file not found")
	}
	if err != nil {
		return nil, err
	}
	if currentStatus == targetStatus {
		return map[string]string{"id": fileID, "status": targetStatus}, nil
	}
	if targetStatus == "deleted" {
		var relationCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM file_asset_relations WHERE file_id = ?`, fileID).Scan(&relationCount); err != nil {
			return nil, err
		}
		if relationCount > 0 {
			return nil, fmt.Errorf("file is still referenced by business relations")
		}
	}
	if _, err := tx.Exec(`UPDATE file_assets SET status = ?, updated_at = ? WHERE id = ?`, targetStatus, time.Now().UTC(), fileID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO file_lifecycle_logs (id, file_id, from_status, to_status, reason, operator_name, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("fll-%d", time.Now().UnixNano()), fileID, currentStatus, targetStatus, fallbackText(reason, ""), fallbackText(operator, ""), time.Now().UTC(),
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"id": fileID, "fromStatus": currentStatus, "status": targetStatus}, nil
}

func (a *app) updateAdminFilesStatus(fileIDs []string, targetStatus, reason, operator string) (map[string]interface{}, error) {
	fileIDs = normalizeAttachmentIDs(fileIDs)
	if len(fileIDs) == 0 {
		return nil, fmt.Errorf("ids are required")
	}
	results := make([]map[string]string, 0, len(fileIDs))
	for _, fileID := range fileIDs {
		item, err := a.updateAdminFileStatus(fileID, targetStatus, reason, operator)
		if err != nil {
			return nil, fmt.Errorf("file %s: %w", fileID, err)
		}
		results = append(results, item)
	}
	return map[string]interface{}{
		"count": len(results),
		"rows":  results,
	}, nil
}

func (a *app) loadTicketTimeline(ticketID string) ([]ticketTimelineItem, error) {
	rows, err := a.db.Query(`SELECT label, content FROM ticket_timelines WHERE ticket_id = ? ORDER BY sort_order ASC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketTimelineItem, 0)
	for rows.Next() {
		var item ticketTimelineItem
		if err := rows.Scan(&item.Label, &item.Content); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) loadTicketNotes(ticketID string) ([]ticketInternalNote, error) {
	rows, err := a.db.Query(`SELECT id, content, created_at, author FROM ticket_internal_notes WHERE ticket_id = ? ORDER BY created_at DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketInternalNote, 0)
	for rows.Next() {
		var (
			item      ticketInternalNote
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.Content, &createdAt, &item.Author); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) loadTicketMessages(ticketID string, publicOnly bool) ([]ticketMessage, error) {
	query := `SELECT id, sender_type, sender_name, message_type, content, attachments_json, is_public, created_at FROM ticket_messages WHERE ticket_id = ?`
	args := []interface{}{ticketID}
	if publicOnly {
		query += ` AND is_public = 1`
	}
	query += ` ORDER BY created_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketMessage, 0)
	for rows.Next() {
		var (
			item           ticketMessage
			rawAttachments string
			isPublic       bool
			createdAt      time.Time
		)
		if err := rows.Scan(&item.ID, &item.SenderType, &item.SenderName, &item.MessageType, &item.Content, &rawAttachments, &isPublic, &createdAt); err != nil {
			return nil, err
		}
		if rawAttachments != "" {
			if err := json.Unmarshal([]byte(rawAttachments), &item.Attachments); err != nil {
				return nil, err
			}
		}
		files, err := a.loadAdminTicketAttachmentFiles(item.Attachments)
		if err != nil {
			return nil, err
		}
		item.AttachmentFiles = files
		item.IsPublic = isPublic
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) loadTicketAssignLogs(ticketID string) ([]ticketAssignLog, error) {
	rows, err := a.db.Query(`SELECT id, from_assignee_name, to_assignee_name, operator_name, reason, created_at
		FROM ticket_assign_logs WHERE ticket_id = ? ORDER BY created_at DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketAssignLog, 0)
	for rows.Next() {
		var (
			item      ticketAssignLog
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.FromAssignee, &item.ToAssignee, &item.Operator, &item.Reason, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) loadTicketStatusLogs(ticketID string) ([]ticketStatusLog, error) {
	rows, err := a.db.Query(`SELECT id, from_status, to_status, operator_name, reason, created_at
		FROM ticket_status_logs WHERE ticket_id = ? ORDER BY created_at DESC`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ticketStatusLog, 0)
	for rows.Next() {
		var (
			item      ticketStatusLog
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.FromStatus, &item.ToStatus, &item.Operator, &item.Reason, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func prependTimelineTx(tx *sql.Tx, ticketID, content string, createdAt time.Time) error {
	var minSort sql.NullInt64
	if err := tx.QueryRow(`SELECT MIN(sort_order) FROM ticket_timelines WHERE ticket_id = ?`, ticketID).Scan(&minSort); err != nil {
		return err
	}
	sortOrder := 10
	if minSort.Valid {
		sortOrder = int(minSort.Int64) - 1
	}
	_, err := tx.Exec(`INSERT INTO ticket_timelines (id, ticket_id, label, content, sort_order, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("%s-timeline-%d", ticketID, time.Now().UnixNano()),
		ticketID,
		createdAt.Format("15:04"),
		content,
		sortOrder,
		createdAt.UTC(),
	)
	return err
}

func insertTicketMessageTx(tx *sql.Tx, messageID, ticketID, senderName, senderType, messageType, content string, attachments []string, isPublic bool, createdAt time.Time) error {
	attachments = normalizeAttachmentIDs(attachments)
	attachmentsJSON, err := json.Marshal(attachments)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO ticket_messages (id, ticket_id, sender_type, sender_name, message_type, content, attachments_json, is_public, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		messageID, ticketID, senderType, senderName, messageType, content, string(attachmentsJSON), isPublic, createdAt)
	return err
}

func ensureTicketTransition(currentStatus, targetStatus, actor string) error {
	if currentStatus == targetStatus {
		return nil
	}

	allowedByActor := map[string]map[string][]string{
		"admin": {
			"待受理":       {"已受理", "已关闭"},
			"已受理":       {"处理中", "待用户补充", "待第三方/内部协同", "待用户确认", "已关闭"},
			"处理中":       {"待用户补充", "待第三方/内部协同", "待用户确认", "已关闭"},
			"待用户补充":     {"已受理", "处理中", "已关闭"},
			"待第三方/内部协同": {"处理中", "待用户确认", "已关闭"},
			"待用户确认":     {"已关闭"},
			"已解决":       {"已关闭", "已重开"},
			"已重开":       {"已受理", "处理中"},
		},
		"merchant": {
			"待用户补充": {"已受理", "处理中"},
			"待用户确认": {"已解决", "已重开"},
			"已解决":   {"已重开"},
			"已关闭":   {"已重开"},
		},
	}

	options := allowedByActor[actor][currentStatus]
	for _, item := range options {
		if item == targetStatus {
			return nil
		}
	}
	return fmt.Errorf("%w: 工单状态不允许从 %s 变更为 %s", errInvalidTicketTransition, currentStatus, targetStatus)
}

func (a *app) updateTicketStatus(id, status, operator, reason string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var currentStatus string
	err = tx.QueryRow(`SELECT status FROM tickets WHERE id = ? LIMIT 1`, id).Scan(&currentStatus)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if err := ensureTicketTransition(currentStatus, strings.TrimSpace(status), "admin"); err != nil {
		return err
	}

	now := time.Now().UTC()
	result, err := tx.Exec(`UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(status), now, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}

	if err := a.insertTicketStatusLogTx(tx, id, currentStatus, strings.TrimSpace(status), operator, fallbackText(reason, "后台状态流转"), now); err != nil {
		return err
	}
	if err := prependTimelineTx(tx, id, operator+" 将工单状态更新为「"+strings.TrimSpace(status)+"」。", now); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) addTicketInternalNote(ticketID, content, author string) (*ticketInternalNote, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`UPDATE tickets SET internal_note_draft = ?, updated_at = ? WHERE id = ?`, content, time.Now().UTC(), ticketID)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}

	note := &ticketInternalNote{
		ID:        "note-" + time.Now().Format("150405"),
		Content:   content,
		CreatedAt: time.Now().UTC().Format("2006-01-02 15:04"),
		Author:    author,
	}
	noteTime, _ := time.ParseInLocation("2006-01-02 15:04", note.CreatedAt, time.UTC)
	_, err = tx.Exec(`INSERT INTO ticket_internal_notes (id, ticket_id, content, created_at, author) VALUES (?, ?, ?, ?, ?)`,
		note.ID, ticketID, note.Content, noteTime, note.Author)
	if err != nil {
		return nil, err
	}

	if err := prependTimelineTx(tx, ticketID, author+" 新增了内部备注。", time.Now().UTC()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return note, nil
}

func (a *app) acceptTicket(ticketID, operator, reason string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentStatus string
	err = tx.QueryRow(`SELECT status FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&currentStatus)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if err := ensureTicketTransition(currentStatus, "已受理", "admin"); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, "已受理", now, ticketID); err != nil {
		return nil, err
	}
	if err := a.insertTicketStatusLogTx(tx, ticketID, currentStatus, "已受理", operator, fallbackText(reason, "运营首次受理"), now); err != nil {
		return nil, err
	}
	if err := prependTimelineTx(tx, ticketID, operator+" 已受理工单并进入分诊阶段。", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"status": "已受理", "acceptedBy": operator}, nil
}

func (a *app) assignTicket(ticketID, assigneeName, operator, reason string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentAssignee string
	err = tx.QueryRow(`SELECT assignee_name FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&currentAssignee)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE tickets SET assignee_name = ?, updated_at = ? WHERE id = ?`, assigneeName, now, ticketID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO ticket_assign_logs (id, ticket_id, from_assignee_name, to_assignee_name, operator_name, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("%s-assign-%d", ticketID, time.Now().UnixNano()), ticketID, currentAssignee, assigneeName, operator, fallbackText(reason, "后台手动分派"), now); err != nil {
		return nil, err
	}
	if err := prependTimelineTx(tx, ticketID, operator+" 将工单分派给「"+assigneeName+"」。", now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"assigneeName": assigneeName, "operator": operator}, nil
}

func (a *app) addTicketReply(ticketID, content string, attachments []string, isPublic bool, messageType, author string) (*ticketMessage, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists string
	err = tx.QueryRow(`SELECT id FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&exists)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	var merchantID string
	var shopID string
	if err := tx.QueryRow(`SELECT merchant_id, shop_id FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&merchantID, &shopID); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	attachments = normalizeAttachmentIDs(attachments)
	message := &ticketMessage{
		ID:              fmt.Sprintf("%s-msg-%d", ticketID, now.UnixNano()),
		SenderType:      "agent",
		SenderName:      author,
		MessageType:     messageType,
		Content:         content,
		Attachments:     attachments,
		AttachmentFiles: nil,
		IsPublic:        isPublic,
		CreatedAt:       now.Format("2006-01-02 15:04"),
	}
	if err := insertTicketMessageTx(tx, message.ID, ticketID, message.SenderName, message.SenderType, message.MessageType, message.Content, attachments, message.IsPublic, now); err != nil {
		return nil, err
	}
	if err := a.bindFileAssetsTx(tx, attachments, merchantID, "", shopID, "ticket", "ticket", ticketID, "agent_reply_attachment"); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE tickets SET updated_at = ? WHERE id = ?`, now, ticketID); err != nil {
		return nil, err
	}
	timelineText := author + " 新增了一条回复。"
	if isPublic {
		timelineText = author + " 向用户发送了一条可见回复。"
	}
	if err := prependTimelineTx(tx, ticketID, timelineText, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return message, nil
}

func (a *app) closeTicket(ticketID, operator, reason string) (map[string]string, error) {
	if err := a.updateTicketStatus(ticketID, "已关闭", operator, fallbackText(reason, "主管强制关闭")); err != nil {
		return nil, err
	}
	return map[string]string{"status": "已关闭", "closedBy": operator}, nil
}

func (a *app) transitionTicketForMerchant(ticketID string, user *merchantUser, targetStatus, reason, timelineText string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var currentStatus, creatorUserID, merchantID string
	err = tx.QueryRow(`SELECT status, creator_user_id, merchant_id FROM tickets WHERE id = ? LIMIT 1`, ticketID).Scan(&currentStatus, &creatorUserID, &merchantID)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if merchantID != user.MerchantID {
		return sql.ErrNoRows
	}
	if user.RoleCode != "merchant_owner" && user.RoleCode != "merchant_admin" && creatorUserID != user.ID {
		return sql.ErrNoRows
	}
	if err := ensureTicketTransition(currentStatus, targetStatus, "merchant"); err != nil {
		return err
	}

	now := time.Now().UTC()
	if targetStatus == "已重开" {
		if _, err := tx.Exec(`UPDATE tickets SET status = ?, reopen_count = reopen_count + 1, updated_at = ? WHERE id = ?`, targetStatus, now, ticketID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, targetStatus, now, ticketID); err != nil {
			return err
		}
	}
	if err := a.insertTicketStatusLogTx(tx, ticketID, currentStatus, targetStatus, user.DisplayName, reason, now); err != nil {
		return err
	}
	if err := prependTimelineTx(tx, ticketID, user.DisplayName+" "+timelineText+"。", now); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) insertTicketStatusLogTx(tx *sql.Tx, ticketID, fromStatus, toStatus, operator, reason string, createdAt time.Time) error {
	_, err := tx.Exec(`INSERT INTO ticket_status_logs (id, ticket_id, from_status, to_status, operator_name, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("%s-status-%d", ticketID, time.Now().UnixNano()), ticketID, fromStatus, toStatus, operator, reason, createdAt)
	return err
}

func (a *app) getTicketStatistics(shopID string) (map[string]interface{}, error) {
	query := `SELECT status, COUNT(*) FROM tickets`
	args := make([]interface{}, 0, 1)
	if strings.TrimSpace(shopID) != "" {
		query += ` WHERE shop_id = ?`
		args = append(args, strings.TrimSpace(shopID))
	}
	query += ` GROUP BY status`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	total := 0
	statusCount := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		statusCount[status] = count
		total += count
	}
	return map[string]interface{}{
		"shopId":     strings.TrimSpace(shopID),
		"total":      total,
		"byStatus":   statusCount,
		"resolved":   statusCount["已解决"],
		"closed":     statusCount["已关闭"],
		"processing": statusCount["处理中"],
	}, nil
}

func (a *app) getTicketSLARecords(shopID string) ([]map[string]string, error) {
	query := `SELECT ticket_no, shop_id, title, status, priority, assignee_name FROM tickets`
	args := make([]interface{}, 0, 1)
	if strings.TrimSpace(shopID) != "" {
		query += ` WHERE shop_id = ?`
		args = append(args, strings.TrimSpace(shopID))
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]map[string]string, 0)
	for rows.Next() {
		var ticketNo, rowShopID, title, status, priority, assignee string
		if err := rows.Scan(&ticketNo, &rowShopID, &title, &status, &priority, &assignee); err != nil {
			return nil, err
		}
		risk := "正常"
		if status == "待受理" || status == "待用户补充" {
			risk = "需关注"
		}
		if priority == "高" && status != "已关闭" && status != "已解决" {
			risk = "高风险"
		}
		result = append(result, map[string]string{
			"ticketNo": ticketNo,
			"shopId":   rowShopID,
			"title":    title,
			"status":   status,
			"priority": priority,
			"assignee": assignee,
			"risk":     risk,
		})
	}
	return result, nil
}

func (a *app) listEnabledBusinessEntries() ([]businessEntryItem, error) {
	rows, err := a.db.Query(`SELECT id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at
		FROM business_entries
		WHERE status = 'enabled'
		ORDER BY sort_no ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]businessEntryItem, 0)
	for rows.Next() {
		var (
			item        businessEntryItem
			allowUpload bool
			createdAt   time.Time
			updatedAt   time.Time
		)
		if err := rows.Scan(&item.ID, &item.EntryCode, &item.RoutePath, &item.EntryName, &item.Description, &item.BizModule, &item.RequestType, &item.DefaultTitle,
			&item.BoundWorkflowID, &item.BoundWorkflowVersionID, &item.Status, &allowUpload, &item.SortNo, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.AllowUpload = allowUpload
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listAdminBusinessEntries(keyword, status string) ([]businessEntryItem, error) {
	query := `SELECT id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at
		FROM business_entries WHERE 1=1`
	args := make([]interface{}, 0, 4)
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query += " AND (entry_name LIKE ? OR entry_code LIKE ? OR route_path LIKE ? OR biz_module LIKE ?)"
		args = append(args, like, like, like, like)
	}
	query += " ORDER BY sort_no ASC, created_at DESC"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]businessEntryItem, 0)
	for rows.Next() {
		var (
			item        businessEntryItem
			allowUpload bool
			createdAt   time.Time
			updatedAt   time.Time
		)
		if err := rows.Scan(&item.ID, &item.EntryCode, &item.RoutePath, &item.EntryName, &item.Description, &item.BizModule, &item.RequestType, &item.DefaultTitle,
			&item.BoundWorkflowID, &item.BoundWorkflowVersionID, &item.Status, &allowUpload, &item.SortNo, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.AllowUpload = allowUpload
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) getBusinessEntryByID(id string) (*businessEntryItem, error) {
	var (
		item        businessEntryItem
		allowUpload bool
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := a.db.QueryRow(`SELECT id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at
		FROM business_entries WHERE id = ? LIMIT 1`, id).
		Scan(&item.ID, &item.EntryCode, &item.RoutePath, &item.EntryName, &item.Description, &item.BizModule, &item.RequestType, &item.DefaultTitle,
			&item.BoundWorkflowID, &item.BoundWorkflowVersionID, &item.Status, &allowUpload, &item.SortNo, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.AllowUpload = allowUpload
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) getBusinessEntryByCode(code string) (*businessEntryItem, error) {
	code = strings.TrimSpace(code)
	var (
		item        businessEntryItem
		allowUpload bool
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := a.db.QueryRow(`SELECT id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at
		FROM business_entries WHERE entry_code = ? ORDER BY updated_at DESC LIMIT 1`, code).
		Scan(&item.ID, &item.EntryCode, &item.RoutePath, &item.EntryName, &item.Description, &item.BizModule, &item.RequestType, &item.DefaultTitle,
			&item.BoundWorkflowID, &item.BoundWorkflowVersionID, &item.Status, &allowUpload, &item.SortNo, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.AllowUpload = allowUpload
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) getBusinessEntryByRoutePath(routePath string) (*businessEntryItem, error) {
	routePath = strings.TrimSpace(routePath)
	var (
		item        businessEntryItem
		allowUpload bool
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := a.db.QueryRow(`SELECT id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at
		FROM business_entries WHERE route_path = ? ORDER BY updated_at DESC LIMIT 1`, routePath).
		Scan(&item.ID, &item.EntryCode, &item.RoutePath, &item.EntryName, &item.Description, &item.BizModule, &item.RequestType, &item.DefaultTitle,
			&item.BoundWorkflowID, &item.BoundWorkflowVersionID, &item.Status, &allowUpload, &item.SortNo, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.AllowUpload = allowUpload
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) businessEntryFieldExists(field, value, excludeID string) (bool, error) {
	query := "SELECT COUNT(*) FROM business_entries WHERE " + field + " = ?"
	args := []interface{}{value}
	if excludeID != "" {
		query += " AND id <> ?"
		args = append(args, excludeID)
	}
	var count int
	if err := a.db.QueryRow(query, args...).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (a *app) createBusinessEntry(payload businessEntryItem) (*businessEntryItem, error) {
	if exists, err := a.businessEntryFieldExists("entry_code", payload.EntryCode, ""); err != nil {
		return nil, err
	} else if exists {
		return nil, errors.New("business entry code already exists")
	}
	if payload.RoutePath != "" {
		if exists, err := a.businessEntryFieldExists("route_path", payload.RoutePath, ""); err != nil {
			return nil, err
		} else if exists {
			return nil, errors.New("business entry route path already exists")
		}
	}
	id := "biz-entry-" + strings.ReplaceAll(payload.EntryCode, "_", "-")
	now := time.Now().UTC()
	_, err := a.db.Exec(`INSERT INTO business_entries (id, entry_code, route_path, entry_name, description, biz_module, request_type, default_title,
		bound_workflow_id, bound_workflow_version_id, status, allow_upload, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, payload.EntryCode, payload.RoutePath, payload.EntryName, payload.Description, payload.BizModule, payload.RequestType, payload.DefaultTitle,
		payload.BoundWorkflowID, payload.BoundWorkflowVersionID, payload.Status, payload.AllowUpload, payload.SortNo, now, now)
	if err != nil {
		return nil, err
	}
	return a.getBusinessEntryByID(id)
}

func (a *app) updateBusinessEntry(id string, payload businessEntryItem) (*businessEntryItem, error) {
	if _, err := a.getBusinessEntryByID(id); err != nil {
		return nil, err
	}
	if exists, err := a.businessEntryFieldExists("entry_code", payload.EntryCode, id); err != nil {
		return nil, err
	} else if exists {
		return nil, errors.New("business entry code already exists")
	}
	if payload.RoutePath != "" {
		if exists, err := a.businessEntryFieldExists("route_path", payload.RoutePath, id); err != nil {
			return nil, err
		} else if exists {
			return nil, errors.New("business entry route path already exists")
		}
	}
	_, err := a.db.Exec(`UPDATE business_entries
		SET entry_code = ?, route_path = ?, entry_name = ?, description = ?, biz_module = ?, request_type = ?, default_title = ?,
			bound_workflow_id = ?, bound_workflow_version_id = ?, status = ?, allow_upload = ?, sort_no = ?, updated_at = ?
		WHERE id = ?`,
		payload.EntryCode, payload.RoutePath, payload.EntryName, payload.Description, payload.BizModule, payload.RequestType, payload.DefaultTitle,
		payload.BoundWorkflowID, payload.BoundWorkflowVersionID, payload.Status, payload.AllowUpload, payload.SortNo, time.Now().UTC(), id)
	if err != nil {
		return nil, err
	}
	return a.getBusinessEntryByID(id)
}

func (a *app) updateBusinessEntryStatus(id, status string) (*businessEntryItem, error) {
	result, err := a.db.Exec(`UPDATE business_entries SET status = ?, updated_at = ? WHERE id = ?`, status, time.Now().UTC(), id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.getBusinessEntryByID(id)
}

func (a *app) listBusinessEntryWorkflowOptions(keyword string) ([]workflowBindingOptionItem, error) {
	query := `SELECT w.id, w.workflow_code, w.workflow_name, w.biz_module, w.request_type, w.status,
		COALESCE(v.id, ''), COALESCE(v.version_no, '')
		FROM workflows w
		LEFT JOIN workflow_versions v ON v.id = (
			SELECT pv.id
			FROM workflow_versions pv
			WHERE pv.workflow_id = w.id AND pv.status = 'published'
			ORDER BY pv.published_at DESC, pv.created_at DESC
			LIMIT 1
		)
		WHERE w.status <> '已删除'`
	args := make([]interface{}, 0, 4)
	if keyword != "" {
		like := "%" + keyword + "%"
		query += ` AND (w.workflow_name LIKE ? OR w.workflow_code LIKE ? OR w.biz_module LIKE ? OR w.request_type LIKE ?)`
		args = append(args, like, like, like, like)
	}
	query += ` ORDER BY
		CASE WHEN v.id IS NULL OR v.id = '' THEN 1 ELSE 0 END ASC,
		w.match_priority DESC,
		w.updated_at DESC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowBindingOptionItem, 0)
	for rows.Next() {
		var item workflowBindingOptionItem
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowCode,
			&item.WorkflowName,
			&item.BizModule,
			&item.RequestType,
			&item.Status,
			&item.PublishedVersionID,
			&item.PublishedVersionNo,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listBusinessEntryWorkflowVersions(workflowID string) ([]workflowBindingVersionItem, error) {
	rows, err := a.db.Query(`SELECT id, workflow_id, version_no, status, change_log, created_by, published_by, created_at, published_at
		FROM workflow_versions
		WHERE workflow_id = ?
		ORDER BY
			CASE status
				WHEN 'published' THEN 0
				WHEN 'approved' THEN 1
				WHEN 'testing' THEN 2
				WHEN 'in_review' THEN 3
				WHEN 'draft' THEN 4
				ELSE 5
			END ASC,
			created_at DESC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowBindingVersionItem, 0)
	for rows.Next() {
		var (
			item        workflowBindingVersionItem
			createdAt   time.Time
			publishedAt sql.NullTime
		)
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowID,
			&item.VersionNo,
			&item.Status,
			&item.ChangeLog,
			&item.CreatedBy,
			&item.PublishedBy,
			&createdAt,
			&publishedAt,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		if publishedAt.Valid {
			item.PublishedAt = publishedAt.Time.UTC().Format("2006-01-02 15:04")
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listWorkflows(keyword, status string) ([]workflowListItem, error) {
	statusExpr := buildWorkflowListStatusSQL("w")
	query := fmt.Sprintf(`SELECT
		w.id,
		w.workflow_code,
		w.biz_module,
		w.request_type,
		w.workflow_name,
		w.category,
		%s AS version_display,
		(SELECT MAX(wr.created_at) FROM workflow_runs wr WHERE wr.workflow_id = w.id) AS last_run_at,
		%s AS display_status,
		w.match_priority,
		w.apikey_id,
		w.provider_code,
		COALESCE(k.key_name, ''),
		COALESCE(k.api_key_value, '')
		FROM workflows w
		LEFT JOIN ai_provider_api_keys k ON k.id = w.apikey_id
		WHERE w.status <> '已删除'`, buildWorkflowListVersionSQL("w"), statusExpr)
	args := make([]interface{}, 0, 3)
	if status != "" {
		query += " AND " + statusExpr + " = ?"
		args = append(args, strings.TrimSpace(status))
	}
	if keyword != "" {
		query += ` AND (
			w.workflow_name LIKE ?
			OR w.category LIKE ?
			OR EXISTS (
				SELECT 1 FROM workflow_versions v
				WHERE v.workflow_id = w.id AND v.version_no LIKE ?
			)
		)`
		like := "%" + strings.TrimSpace(keyword) + "%"
		args = append(args, like, like, like)
	}
	query += ` ORDER BY COALESCE(
		(SELECT MAX(wr.created_at) FROM workflow_runs wr WHERE wr.workflow_id = w.id),
		w.updated_at
	) DESC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowListItem, 0)
	for rows.Next() {
		var (
			item      workflowListItem
			lastRunAt sql.NullTime
			rawKey    string
		)
		if err := rows.Scan(&item.ID, &item.WorkflowCode, &item.BizModule, &item.RequestType, &item.WorkflowName, &item.Category, &item.Version, &lastRunAt, &item.Status, &item.MatchPriority, &item.APIKeyID, &item.ProviderCode, &item.APIKeyName, &rawKey); err != nil {
			return nil, err
		}
		item.APIKeyMasked = maskAPIKeyValue(rawKey)
		item.Runtime = formatWorkflowRuntime(lastRunAt)
		items = append(items, item)
	}
	return items, nil
}

func buildWorkflowListVersionSQL(workflowAlias string) string {
	if strings.TrimSpace(workflowAlias) == "" {
		workflowAlias = "w"
	}
	return fmt.Sprintf(`COALESCE(
		(SELECT v.version_no
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'testing'
			ORDER BY v.created_at DESC
			LIMIT 1),
		(SELECT v.version_no
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'approved'
			ORDER BY v.created_at DESC
			LIMIT 1),
		(SELECT v.version_no
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'published'
			ORDER BY COALESCE(v.published_at, v.created_at) DESC, v.created_at DESC
			LIMIT 1),
		(SELECT v.version_no
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status <> 'deleted'
			ORDER BY v.created_at DESC
			LIMIT 1),
		%s.version
	)`, workflowAlias, workflowAlias, workflowAlias, workflowAlias, workflowAlias)
}

func buildWorkflowListStatusSQL(workflowAlias string) string {
	if strings.TrimSpace(workflowAlias) == "" {
		workflowAlias = "w"
	}
	return fmt.Sprintf(`CASE
		WHEN (
			SELECT COUNT(*)
			FROM workflow_runs wr
			WHERE wr.workflow_id = %s.id
				AND wr.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)
		) > 0 AND (
			SELECT COALESCE(SUM(CASE WHEN wr.status = 'failed' THEN 1 ELSE 0 END), 0)
			FROM workflow_runs wr
			WHERE wr.workflow_id = %s.id
				AND wr.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)
		) * 100.0 / (
			SELECT COUNT(*)
			FROM workflow_runs wr
			WHERE wr.workflow_id = %s.id
				AND wr.created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY)
		) >= 3 THEN '失败告警'
		WHEN EXISTS (
			SELECT 1
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'testing'
		) THEN '测试中'
		WHEN EXISTS (
			SELECT 1
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'approved'
		) THEN '待发布'
		WHEN EXISTS (
			SELECT 1
			FROM workflow_versions v
			WHERE v.workflow_id = %s.id AND v.status = 'published'
		) THEN '已发布'
		ELSE '待发布'
	END`, workflowAlias, workflowAlias, workflowAlias, workflowAlias, workflowAlias, workflowAlias)
}

func formatWorkflowRuntime(lastRunAt sql.NullTime) string {
	if !lastRunAt.Valid {
		return "未运行"
	}
	delta := time.Since(lastRunAt.Time.UTC())
	if delta < 0 {
		delta = 0
	}
	switch {
	case delta < time.Minute:
		return "刚刚"
	case delta < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(delta/time.Minute))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(delta/time.Hour))
	case delta < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(delta/(24*time.Hour)))
	default:
		return lastRunAt.Time.UTC().Format("2006-01-02")
	}
}

func (a *app) getWorkflowDetail(id string) (*workflowDetail, error) {
	var detail workflowDetail
	var lastRunAt sql.NullTime
	var rawKey string
	err := a.db.QueryRow(fmt.Sprintf(`SELECT
		w.id,
		w.workflow_code,
		w.biz_module,
		w.request_type,
		w.workflow_name,
		w.category,
		w.match_priority,
		w.apikey_id,
		w.provider_code,
		COALESCE(k.key_name, ''),
		COALESCE(k.api_key_value, ''),
		COALESCE(k.is_active, 0),
		%s AS version_display,
		(SELECT MAX(wr.created_at) FROM workflow_runs wr WHERE wr.workflow_id = w.id) AS last_run_at,
		%s AS display_status
		FROM workflows w
		LEFT JOIN ai_provider_api_keys k ON k.id = w.apikey_id
		WHERE w.id = ? AND w.status <> '已删除' LIMIT 1`, buildWorkflowListVersionSQL("w"), buildWorkflowListStatusSQL("w")), id).
		Scan(&detail.ID, &detail.WorkflowCode, &detail.BizModule, &detail.RequestType, &detail.WorkflowName, &detail.Category, &detail.MatchPriority, &detail.APIKeyID, &detail.ProviderCode, &detail.APIKeyName, &rawKey, &detail.APIKeyAvailable, &detail.Version, &lastRunAt, &detail.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	detail.APIKeyMasked = maskAPIKeyValue(rawKey)
	detail.Runtime = formatWorkflowRuntime(lastRunAt)
	detail.Description = fmt.Sprintf("%s 的服务端工作流治理详情。匹配模块 %s / %s。", detail.WorkflowName, fallbackText(detail.BizModule, "-"), fallbackText(detail.RequestType, "-"))
	if keys, err := a.listAvailableAPIKeysForBinding(detail.ProviderCode); err == nil {
		detail.AvailableAPIKeys = keys
	}
	versions, err := a.listWorkflowVersions(id)
	if err != nil {
		return nil, err
	}
	detail.Versions = versions
	for _, item := range versions {
		if item.Status == "published" {
			detail.PublishedVersion = item.VersionNo
			break
		}
	}
	detail.Reviews, err = a.listWorkflowReviews(id)
	if err != nil {
		return nil, err
	}
	detail.RecentTests, err = a.listWorkflowTestRuns(id)
	if err != nil {
		return nil, err
	}
	detail.QualityStats, err = a.getWorkflowQualityStats(id)
	if err != nil {
		return nil, err
	}
	detail.AuditLogs, err = a.listAdminAuditLogsByTarget("", "", "workflow", id, 20)
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

func (a *app) listWorkflowVersions(workflowID string) ([]workflowVersionItem, error) {
	rows, err := a.db.Query(`SELECT
			v.id,
			v.version_no,
			v.status,
			v.change_log,
			v.definition_json,
			v.created_by,
			v.reviewed_by,
			v.published_by,
			v.published_at,
			v.created_at,
			EXISTS(SELECT 1 FROM workflow_runs wr WHERE wr.workflow_version_id = v.id) AS has_runtime_records,
			EXISTS(SELECT 1 FROM workflow_test_runs wtr WHERE wtr.workflow_version_id = v.id) AS has_test_records
		FROM workflow_versions v
		WHERE v.workflow_id = ? AND v.status <> 'deleted'
		ORDER BY v.created_at DESC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowVersionItem, 0)
	for rows.Next() {
		var (
			item              workflowVersionItem
			publishedAt       sql.NullTime
			createdAt         time.Time
			hasRuntimeRecords bool
			hasTestRecords    bool
		)
		if err := rows.Scan(
			&item.ID,
			&item.VersionNo,
			&item.Status,
			&item.ChangeLog,
			&item.DefinitionJSON,
			&item.CreatedBy,
			&item.ReviewedBy,
			&item.PublishedBy,
			&publishedAt,
			&createdAt,
			&hasRuntimeRecords,
			&hasTestRecords,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		if publishedAt.Valid {
			item.PublishedAt = publishedAt.Time.UTC().Format("2006-01-02 15:04")
		}
		item.DeleteBlockedReason = workflowVersionDeleteBlockedReason(item.Status, hasRuntimeRecords, hasTestRecords)
		item.CanDelete = item.DeleteBlockedReason == ""
		items = append(items, item)
	}
	return items, nil
}

func (a *app) getWorkflowVersionByID(versionID string) (*workflowVersionItem, error) {
	var (
		item              workflowVersionItem
		publishedAt       sql.NullTime
		createdAt         time.Time
		hasRuntimeRecords bool
		hasTestRecords    bool
	)
	err := a.db.QueryRow(`SELECT
			v.id,
			v.version_no,
			v.status,
			v.change_log,
			v.definition_json,
			v.created_by,
			v.reviewed_by,
			v.published_by,
			v.published_at,
			v.created_at,
			EXISTS(SELECT 1 FROM workflow_runs wr WHERE wr.workflow_version_id = v.id) AS has_runtime_records,
			EXISTS(SELECT 1 FROM workflow_test_runs wtr WHERE wtr.workflow_version_id = v.id) AS has_test_records
		FROM workflow_versions v
		WHERE v.id = ? AND v.status <> 'deleted'
		LIMIT 1`, versionID).
		Scan(
			&item.ID,
			&item.VersionNo,
			&item.Status,
			&item.ChangeLog,
			&item.DefinitionJSON,
			&item.CreatedBy,
			&item.ReviewedBy,
			&item.PublishedBy,
			&publishedAt,
			&createdAt,
			&hasRuntimeRecords,
			&hasTestRecords,
		)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
	if publishedAt.Valid {
		item.PublishedAt = publishedAt.Time.UTC().Format("2006-01-02 15:04")
	}
	item.DeleteBlockedReason = workflowVersionDeleteBlockedReason(item.Status, hasRuntimeRecords, hasTestRecords)
	item.CanDelete = item.DeleteBlockedReason == ""
	return &item, nil
}

func workflowVersionDeleteBlockedReason(status string, hasRuntimeRecords, hasTestRecords bool) string {
	// 仅已发布版本禁止删除（有运行/测试记录的非发布版本将走软删除，保留历史）
	if status == "published" {
		return "published workflow version cannot be deleted"
	}
	_ = hasRuntimeRecords
	_ = hasTestRecords
	return ""
}

func (a *app) listWorkflowReviews(workflowID string) ([]workflowReviewItem, error) {
	rows, err := a.db.Query(`SELECT r.id, r.reviewer_name, r.review_status, r.review_comment, r.created_at
		FROM workflow_reviews r
		JOIN workflow_versions v ON v.id = r.workflow_version_id
		WHERE v.workflow_id = ?
		ORDER BY r.created_at DESC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowReviewItem, 0)
	for rows.Next() {
		var (
			item      workflowReviewItem
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.ReviewerName, &item.ReviewStatus, &item.ReviewComment, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) listWorkflowTestRuns(workflowID string) ([]workflowTestRunItem, error) {
	rows, err := a.db.Query(`SELECT t.id, t.test_type, t.test_status, t.summary, t.operator_name, t.expected_text, t.actual_text, t.assertion_status, t.assertion_summary, t.workflow_run_id, t.created_at
		FROM workflow_test_runs t
		JOIN workflow_versions v ON v.id = t.workflow_version_id
		WHERE v.workflow_id = ?
		ORDER BY t.created_at DESC
		LIMIT 10`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]workflowTestRunItem, 0)
	for rows.Next() {
		var (
			item             workflowTestRunItem
			createdAt        time.Time
			expectedText     sql.NullString
			actualText       sql.NullString
			assertionStatus  sql.NullString
			assertionSummary sql.NullString
			workflowRunID    sql.NullString
		)
		if err := rows.Scan(&item.ID, &item.TestType, &item.TestStatus, &item.Summary, &item.Operator, &expectedText, &actualText, &assertionStatus, &assertionSummary, &workflowRunID, &createdAt); err != nil {
			return nil, err
		}
		item.ExpectedText = strings.TrimSpace(expectedText.String)
		item.ActualText = strings.TrimSpace(actualText.String)
		item.AssertionStatus = strings.TrimSpace(assertionStatus.String)
		item.AssertionSummary = strings.TrimSpace(assertionSummary.String)
		item.WorkflowRunID = strings.TrimSpace(workflowRunID.String)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) getWorkflowQualityStats(workflowID string) (workflowQualityStats, error) {
	stats := workflowQualityStats{}
	var (
		totalRuns        sql.NullInt64
		successRuns      sql.NullInt64
		failedRuns       sql.NullInt64
		runningRuns      sql.NullInt64
		recent7dRuns     sql.NullInt64
		recent7dFailures sql.NullInt64
		avgDurationSec   sql.NullFloat64
	)
	err := a.db.QueryRow(`SELECT
		COUNT(1) AS total_runs,
		SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END) AS success_runs,
		SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) AS failed_runs,
		SUM(CASE WHEN status IN ('running', 'queued') THEN 1 ELSE 0 END) AS running_runs,
		SUM(CASE WHEN created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY) THEN 1 ELSE 0 END) AS recent_7d_runs,
		SUM(CASE WHEN created_at >= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY) AND status = 'failed' THEN 1 ELSE 0 END) AS recent_7d_failures,
		AVG(CASE WHEN finished_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, started_at, finished_at) END) AS avg_duration_sec
		FROM workflow_runs
		WHERE workflow_id = ?`, workflowID).
		Scan(&totalRuns, &successRuns, &failedRuns, &runningRuns, &recent7dRuns, &recent7dFailures, &avgDurationSec)
	if err != nil {
		return stats, err
	}
	stats.TotalRuns = int(totalRuns.Int64)
	stats.SuccessRuns = int(successRuns.Int64)
	stats.FailedRuns = int(failedRuns.Int64)
	stats.RunningRuns = int(runningRuns.Int64)
	stats.Recent7dRuns = int(recent7dRuns.Int64)
	stats.Recent7dFailures = int(recent7dFailures.Int64)
	stats.AvgDurationSec = roundOneDecimal(avgDurationSec.Float64)
	if stats.TotalRuns > 0 {
		stats.FailureRate = roundOneDecimal(float64(stats.FailedRuns) * 100 / float64(stats.TotalRuns))
	}
	return stats, nil
}

func (a *app) createWorkflow(workflowCode, bizModule, requestType, workflowName, category string, matchPriority int, apikeyID, providerCode string) (*workflowDetail, error) {
	workflowCode = strings.TrimSpace(workflowCode)
	bizModule = normalizeBizModule(bizModule)
	requestType = strings.TrimSpace(requestType)
	workflowName = strings.TrimSpace(workflowName)
	category = fallbackText(strings.TrimSpace(category), "analysis")
	apikeyID = strings.TrimSpace(apikeyID)
	providerCode = strings.TrimSpace(providerCode)
	if workflowCode == "" || workflowName == "" || bizModule == "" || requestType == "" {
		return nil, fmt.Errorf("workflowCode, bizModule, requestType and workflowName are required")
	}
	if matchPriority <= 0 {
		matchPriority = 100
	}
	if err := a.db.QueryRow(`SELECT id FROM workflows WHERE workflow_code = ? AND status <> '已删除' LIMIT 1`, workflowCode).Scan(new(string)); err == nil {
		return nil, fmt.Errorf("workflowCode already exists")
	} else if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if apikeyID != "" {
		if err := a.validateWorkflowBoundAPIKey(apikeyID, providerCode); err != nil {
			return nil, err
		}
	}
	token, err := randomToken(10)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := "workflow_" + token
	if _, err := a.db.Exec(`INSERT INTO workflows (id, workflow_code, biz_module, request_type, workflow_name, category, version, runtime, status, match_priority, apikey_id, provider_code, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, workflowCode, bizModule, requestType, workflowName, category, "", "未运行", "待发布", matchPriority, apikeyID, providerCode, now); err != nil {
		return nil, err
	}
	return a.getWorkflowDetail(id)
}

func (a *app) updateWorkflow(id, workflowCode, bizModule, requestType, workflowName, category string, matchPriority int, apikeyID, providerCode string) (*workflowDetail, error) {
	detail, err := a.getWorkflowDetail(id)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		return nil, sql.ErrNoRows
	}
	workflowCode = fallbackText(strings.TrimSpace(workflowCode), detail.WorkflowCode)
	bizModule = fallbackText(normalizeBizModule(bizModule), detail.BizModule)
	requestType = fallbackText(strings.TrimSpace(requestType), detail.RequestType)
	workflowName = fallbackText(strings.TrimSpace(workflowName), detail.WorkflowName)
	category = fallbackText(strings.TrimSpace(category), detail.Category)
	if matchPriority <= 0 {
		matchPriority = detail.MatchPriority
		if matchPriority <= 0 {
			matchPriority = 100
		}
	}
	apikeyID = strings.TrimSpace(apikeyID)
	if apikeyID == "" {
		apikeyID = detail.APIKeyID
	}
	providerCode = strings.TrimSpace(providerCode)
	if providerCode == "" {
		providerCode = detail.ProviderCode
	}
	if workflowCode == "" || bizModule == "" || requestType == "" || workflowName == "" {
		return nil, fmt.Errorf("workflowCode, bizModule, requestType and workflowName are required")
	}
	if err := a.db.QueryRow(`SELECT id FROM workflows WHERE workflow_code = ? AND id <> ? AND status <> '已删除' LIMIT 1`, workflowCode, id).Scan(new(string)); err == nil {
		return nil, fmt.Errorf("workflowCode already exists")
	} else if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if apikeyID != "" {
		if err := a.validateWorkflowBoundAPIKey(apikeyID, providerCode); err != nil {
			return nil, err
		}
	}
	if _, err := a.db.Exec(`UPDATE workflows
		SET workflow_code = ?, biz_module = ?, request_type = ?, workflow_name = ?, category = ?, match_priority = ?, apikey_id = ?, provider_code = ?, updated_at = ?
		WHERE id = ? AND status <> '已删除'`,
		workflowCode, bizModule, requestType, workflowName, category, matchPriority, apikeyID, providerCode, time.Now().UTC(), id); err != nil {
		return nil, err
	}
	return a.getWorkflowDetail(id)
}

// validateWorkflowBoundAPIKey 校验工作流要绑定的 API Key 是否可用：
//  1. 必须存在
//  2. 若同时指定 provider_code，必须与 key 自身的 provider_code 一致
func (a *app) validateWorkflowBoundAPIKey(apikeyID, providerCode string) error {
	apikeyID = strings.TrimSpace(apikeyID)
	if apikeyID == "" {
		return nil
	}
	var existingProvider string
	if err := a.db.QueryRow(`SELECT provider_code FROM ai_provider_api_keys WHERE id = ? LIMIT 1`, apikeyID).Scan(&existingProvider); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("apikeyId %s 不存在", apikeyID)
		}
		return err
	}
	if providerCode != "" && !strings.EqualFold(providerCode, existingProvider) {
		return fmt.Errorf("apikeyId %s 的 provider_code 是 %s，与请求的 %s 不一致", apikeyID, existingProvider, providerCode)
	}
	return nil
}

// listAvailableAPIKeysForBinding 供工作流详情页展示可选 API Key 下拉。
// 默认返回所有可用的 key；按 providerCode 过滤会只返回同供应商。
func (a *app) listAvailableAPIKeysForBinding(providerCode string) ([]availableAPIKeyItem, error) {
	items := make([]availableAPIKeyItem, 0)
	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(providerCode) == "" {
		rows, err = a.db.Query(`SELECT id, provider_code, key_name, api_key_value, default_model_name, is_active
			FROM ai_provider_api_keys ORDER BY provider_code ASC, priority ASC, key_name ASC`)
	} else {
		rows, err = a.db.Query(`SELECT id, provider_code, key_name, api_key_value, default_model_name, is_active
			FROM ai_provider_api_keys WHERE provider_code = ? ORDER BY priority ASC, key_name ASC`, strings.TrimSpace(providerCode))
	}
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			item     availableAPIKeyItem
			rawKey   string
			isActive int
		)
		if err := rows.Scan(&item.ID, &item.ProviderCode, &item.KeyName, &rawKey, &item.DefaultModel, &isActive); err != nil {
			return items, err
		}
		item.MaskedKey = maskAPIKeyValue(rawKey)
		item.IsActive = isActive == 1
		items = append(items, item)
	}
	return items, nil
}

func (a *app) deleteWorkflow(id string) error {
	result, err := a.db.Exec(`UPDATE workflows SET status = '已删除', updated_at = ? WHERE id = ? AND status <> '已删除'`, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (a *app) createWorkflowVersion(workflowID, versionNo, definitionJSON, changeLog, operator string) (*workflowVersionItem, error) {
	var exists string
	if err := a.db.QueryRow(`SELECT id FROM workflows WHERE id = ? AND status <> '已删除' LIMIT 1`, workflowID).Scan(&exists); err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	} else if err != nil {
		return nil, err
	}

	versionNo = strings.TrimSpace(versionNo)
	if versionNo == "" {
		return nil, fmt.Errorf("versionNo is required")
	}
	if definitionJSON == "" {
		definitionJSON = `{"nodes":[{"code":"start","type":"start"},{"code":"end","type":"end"}]}`
	}
	if _, err := parseWorkflowDefinition(definitionJSON); err != nil {
		return nil, fmt.Errorf("invalid workflow definition: %w", err)
	}
	if changeLog == "" {
		changeLog = "创建新版本草稿。"
	}

	now := time.Now().UTC()
	id := fmt.Sprintf("%s-version-%d", workflowID, time.Now().UnixNano())
	_, err := a.db.Exec(`INSERT INTO workflow_versions (id, workflow_id, version_no, status, definition_json, change_log, created_by, reviewed_by, published_by, published_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', '', NULL, ?)`,
		id, workflowID, versionNo, "draft", definitionJSON, changeLog, operator, now)
	if err != nil {
		return nil, err
	}
	return &workflowVersionItem{
		ID:             id,
		VersionNo:      versionNo,
		Status:         "draft",
		ChangeLog:      changeLog,
		DefinitionJSON: definitionJSON,
		CreatedBy:      operator,
		CreatedAt:      now.Format("2006-01-02 15:04"),
	}, nil
}

func (a *app) updateWorkflowVersion(versionID, versionNo, definitionJSON, changeLog, operator string) (*workflowVersionItem, error) {
	var (
		currentVersionNo string
		currentStatus    string
		currentDef       string
		currentChangeLog string
	)
	err := a.db.QueryRow(`SELECT version_no, status, definition_json, change_log
		FROM workflow_versions
		WHERE id = ?
		LIMIT 1`, versionID).Scan(&currentVersionNo, &currentStatus, &currentDef, &currentChangeLog)
	if err != nil {
		return nil, err
	}
	if currentStatus == "published" || currentStatus == "deprecated" || currentStatus == "rolled_back" {
		return nil, fmt.Errorf("current workflow version is read-only")
	}
	versionNo = fallbackText(strings.TrimSpace(versionNo), currentVersionNo)
	definitionJSON = fallbackText(strings.TrimSpace(definitionJSON), currentDef)
	changeLog = fallbackText(strings.TrimSpace(changeLog), currentChangeLog)
	if _, err := parseWorkflowDefinition(definitionJSON); err != nil {
		return nil, fmt.Errorf("invalid workflow definition: %w", err)
	}
	if _, err := a.db.Exec(`UPDATE workflow_versions
		SET version_no = ?, definition_json = ?, change_log = ?, created_by = ?
		WHERE id = ?`,
		versionNo, definitionJSON, changeLog, fallbackText(operator, "system"), versionID); err != nil {
		return nil, err
	}
	return a.getWorkflowVersionByID(versionID)
}

func (a *app) deleteWorkflowVersion(versionID string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var workflowID, status string
	err = tx.QueryRow(`SELECT workflow_id, status FROM workflow_versions WHERE id = ? LIMIT 1`, versionID).Scan(&workflowID, &status)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	if status == "published" {
		return fmt.Errorf("published workflow version cannot be deleted")
	}

	var runCount int
	if err := tx.QueryRow(`SELECT COUNT(1) FROM workflow_runs WHERE workflow_version_id = ?`, versionID).Scan(&runCount); err != nil {
		return err
	}

	var testRunCount int
	if err := tx.QueryRow(`SELECT COUNT(1) FROM workflow_test_runs WHERE workflow_version_id = ?`, versionID).Scan(&testRunCount); err != nil {
		return err
	}

	softDeleted := runCount > 0 || testRunCount > 0
	if softDeleted {
		if _, err := tx.Exec(`UPDATE workflow_versions
			SET status = 'deleted', published_by = '', published_at = NULL
			WHERE id = ?`, versionID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`DELETE FROM workflow_reviews WHERE workflow_version_id = ?`, versionID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM workflow_versions WHERE id = ?`, versionID); err != nil {
			return err
		}
	}

	var latestVersionNo string
	err = tx.QueryRow(`SELECT version_no FROM workflow_versions
		WHERE workflow_id = ? AND status <> 'deleted'
		ORDER BY created_at DESC LIMIT 1`, workflowID).Scan(&latestVersionNo)
	switch {
	case err == sql.ErrNoRows:
		if _, err := tx.Exec(`UPDATE workflows SET version = '', updated_at = ? WHERE id = ?`, time.Now().UTC(), workflowID); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(`UPDATE workflows SET version = ?, updated_at = ? WHERE id = ?`, latestVersionNo, time.Now().UTC(), workflowID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (a *app) reviewWorkflowVersion(versionID, reviewStatus, reviewComment, reviewer string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentStatus string
	if err := tx.QueryRow(`SELECT status FROM workflow_versions WHERE id = ? LIMIT 1`, versionID).Scan(&currentStatus); err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	} else if err != nil {
		return nil, err
	}

	reviewStatus = strings.TrimSpace(reviewStatus)
	nextStatus := "in_review"
	switch reviewStatus {
	case "submitted", "in_review":
		if currentStatus == "published" || currentStatus == "deprecated" || currentStatus == "rolled_back" {
			return nil, fmt.Errorf("published workflow version can not enter review")
		}
		nextStatus = "in_review"
	case "approved":
		nextStatus = "approved"
	case "rejected":
		nextStatus = "draft"
	default:
		return nil, fmt.Errorf("invalid reviewStatus")
	}
	_, err = tx.Exec(`UPDATE workflow_versions SET status = ?, reviewed_by = ? WHERE id = ?`, nextStatus, reviewer, versionID)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(`INSERT INTO workflow_reviews (id, workflow_version_id, reviewer_name, review_status, review_comment, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("%s-review-%d", versionID, time.Now().UnixNano()), versionID, reviewer, reviewStatus, fallbackText(reviewComment, "完成版本审查。"), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"status": nextStatus, "reviewedBy": reviewer}, nil
}

func (a *app) testWorkflowVersion(versionID, testType, summary, title, prompt, bizID, expectedText string, input map[string]interface{}, operator string) (map[string]interface{}, error) {
	target, err := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if _, err := a.db.Exec(`UPDATE workflow_versions SET status = ? WHERE id = ?`, "testing", versionID); err != nil {
		return nil, err
	}
	payload := workflowExecuteRequest{
		RequestID:         "",
		WorkflowID:        target.WorkflowID,
		WorkflowVersionID: target.VersionID,
		BizModule:         fallbackText(target.BizModule, "admin_workflow"),
		RequestType:       fallbackText(target.RequestType, "admin_test"),
		BizID:             strings.TrimSpace(bizID),
		Title:             fallbackText(strings.TrimSpace(title), "管理后台工作流版本测试"),
		Prompt:            fallbackText(strings.TrimSpace(prompt), "请按照当前工作流定义处理本次测试任务，并输出结构化结论。"),
		Input:             input,
	}
	testUser := &merchantUser{
		ID:           "admin-workflow-test",
		MerchantID:   "",
		MerchantName: "管理后台测试",
		DisplayName:  operator,
		RoleCode:     "ai_engineer",
		Username:     operator,
	}
	run, execErr := a.executeWorkflowRunWithTarget(context.Background(), testUser, payload, target)
	now := time.Now().UTC()
	testStatus := "passed"
	nextStatus := "approved"
	resultSummary := fallbackText(summary, "管理后台完成工作流版本测试。")
	runID := ""
	actualText := ""
	assertionStatus := "not_configured"
	assertionSummary := "未配置预期文本断言。"
	if run != nil {
		runID = run.ID
		actualText = strings.TrimSpace(extractWorkflowHistoryText(run.OutputJSON))
	}
	if execErr != nil {
		testStatus = "failed"
		nextStatus = "draft"
		resultSummary = fallbackText(summary, "管理后台工作流版本测试失败。")
		resultSummary = resultSummary + " 失败原因：" + execErr.Error()
		assertionStatus = "execution_failed"
		assertionSummary = "工作流执行失败，未通过断言。"
	} else if strings.TrimSpace(expectedText) != "" {
		expectedText = strings.TrimSpace(expectedText)
		if strings.Contains(strings.ToLower(actualText), strings.ToLower(expectedText)) {
			assertionStatus = "passed"
			assertionSummary = "实际输出包含预期文本片段。"
		} else {
			assertionStatus = "failed"
			assertionSummary = "实际输出未命中预期文本片段。"
			testStatus = "failed"
			nextStatus = "draft"
		}
	}
	if runID != "" {
		resultSummary = resultSummary + " 运行ID：" + runID
	}
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE workflow_versions SET status = ? WHERE id = ?`, nextStatus, versionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO workflow_test_runs (
		id, workflow_version_id, test_type, test_status, summary, workflow_run_id, expected_text, actual_text, assertion_status, assertion_summary, operator_name, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("%s-test-%d", versionID, time.Now().UnixNano()), versionID, fallbackText(testType, "全链路测试"), testStatus, resultSummary, runID, nullIfBlank(expectedText), nullIfBlank(actualText), assertionStatus, assertionSummary, operator, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflows SET runtime = ?, updated_at = ? WHERE id = ?`, "刚刚测试", now, target.WorkflowID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"versionNo":        target.VersionNo,
		"status":           nextStatus,
		"testStatus":       testStatus,
		"operator":         operator,
		"workflowRunId":    runID,
		"actualText":       actualText,
		"expectedText":     expectedText,
		"assertionStatus":  assertionStatus,
		"assertionSummary": assertionSummary,
	}, nil
}

func (a *app) publishWorkflowVersion(versionID, changeLog, operator string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var workflowID, versionNo, currentStatus string
	err = tx.QueryRow(`SELECT workflow_id, version_no, status FROM workflow_versions WHERE id = ? LIMIT 1`, versionID).Scan(&workflowID, &versionNo, &currentStatus)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if currentStatus != "approved" && currentStatus != "published" {
		return nil, fmt.Errorf("workflow version must be approved before publish")
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE workflow_versions SET status = 'deprecated' WHERE workflow_id = ? AND id <> ? AND status = 'published'`, workflowID, versionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflow_versions SET status = 'published', published_by = ?, published_at = ?, change_log = ? WHERE id = ?`,
		operator, now, fallbackText(changeLog, "发布为当前线上版本。"), versionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflows SET version = ?, status = ?, runtime = ?, updated_at = ? WHERE id = ?`,
		versionNo, "已发布", "刚刚发布", now, workflowID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"versionNo": versionNo, "status": "published", "publishedBy": operator}, nil
}

func (a *app) rollbackWorkflowVersion(currentVersionID, targetVersionID, reason, operator string) (map[string]string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var workflowID string
	err = tx.QueryRow(`SELECT workflow_id FROM workflow_versions WHERE id = ? LIMIT 1`, currentVersionID).Scan(&workflowID)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}

	var targetWorkflowID, targetVersionNo string
	err = tx.QueryRow(`SELECT workflow_id, version_no FROM workflow_versions WHERE id = ? LIMIT 1`, targetVersionID).Scan(&targetWorkflowID, &targetVersionNo)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if workflowID != targetWorkflowID {
		return nil, fmt.Errorf("workflow version mismatch")
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE workflow_versions SET status = 'rolled_back' WHERE id = ?`, currentVersionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflow_versions SET status = 'published', published_by = ?, published_at = ?, change_log = ? WHERE id = ?`,
		operator, now, fallbackText(reason, "执行版本回滚，恢复稳定版本。"), targetVersionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE workflows SET version = ?, status = ?, runtime = ?, updated_at = ? WHERE id = ?`,
		targetVersionNo, "已发布", "刚刚回滚", now, workflowID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]string{"versionNo": targetVersionNo, "status": "published", "rolledBackBy": operator}, nil
}

func fallbackText(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func nullIfBlank(value string) interface{} {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
