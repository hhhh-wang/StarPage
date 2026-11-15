-- +goose Up
ALTER TABLE ai_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_providers FORCE ROW LEVEL SECURITY;
ALTER TABLE ai_models ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_models FORCE ROW LEVEL SECURITY;
CREATE POLICY ai_providers_projection ON ai_providers USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY ai_models_projection ON ai_models USING (current_setting('app.repository_projection',true)='1') WITH CHECK (current_setting('app.repository_projection',true)='1');
CREATE POLICY ai_providers_platform_read ON ai_providers FOR SELECT USING (current_setting('app.platform_read_scope',true)='ai' OR current_setting('app.statistics_scope',true)='runtime');
CREATE POLICY ai_models_platform_read ON ai_models FOR SELECT USING (current_setting('app.platform_read_scope',true)='ai');

-- +goose Down
DROP POLICY ai_providers_projection ON ai_providers;
DROP POLICY ai_models_projection ON ai_models;
DROP POLICY ai_providers_platform_read ON ai_providers;
DROP POLICY ai_models_platform_read ON ai_models;
ALTER TABLE ai_providers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE ai_providers DISABLE ROW LEVEL SECURITY;
ALTER TABLE ai_models NO FORCE ROW LEVEL SECURITY;
ALTER TABLE ai_models DISABLE ROW LEVEL SECURITY;
