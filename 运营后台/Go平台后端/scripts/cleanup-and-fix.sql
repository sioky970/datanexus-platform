DELETE FROM user_industry_daily_requests WHERE request_date = '2026-07-30';
DELETE FROM industry_daily_data WHERE data_date = '2026-07-30';
UPDATE ai_model_presets SET max_tokens=16384 WHERE preset_code='report_standard';
UPDATE ai_provider_api_keys SET consecutive_failures=0, last_error='' WHERE provider_code='deepseek';
SELECT COUNT(*) as clean_requests FROM user_industry_daily_requests;
SELECT COUNT(*) as clean_data FROM industry_daily_data;
SELECT preset_code, max_tokens, timeout_ms FROM ai_model_presets WHERE preset_code='report_standard';
