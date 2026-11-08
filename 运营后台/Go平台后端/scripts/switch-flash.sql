DELETE FROM user_industry_daily_requests WHERE request_date = '2026-07-30';
DELETE FROM industry_daily_data WHERE data_date = '2026-07-30';
UPDATE ai_model_presets SET default_model_name='deepseek-v4-flash', max_tokens=32768, timeout_ms=300000 WHERE preset_code='report_standard';
UPDATE ai_provider_api_keys SET consecutive_failures=0, last_error='' WHERE provider_code='deepseek';
SELECT preset_code, default_model_name, max_tokens, timeout_ms FROM ai_model_presets WHERE preset_code='report_standard';
