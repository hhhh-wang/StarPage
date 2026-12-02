import json
from pathlib import Path

import yaml


class UniqueLoader(yaml.SafeLoader):
    pass


def unique_mapping(loader, node, deep=False):
    loader.flatten_mapping(node)
    result = {}
    for key_node, value_node in node.value:
        key = loader.construct_object(key_node, deep=deep)
        if key in result:
            raise ValueError(f"Duplicate YAML key: {key}")
        result[key] = loader.construct_object(value_node, deep=deep)
    return result


UniqueLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, unique_mapping)
document = yaml.load(Path(__file__).with_name("openapi.yaml").read_text(encoding="utf-8"), Loader=UniqueLoader)
references = []


def inspect(value):
    if isinstance(value, dict):
        reference = value.get("$ref")
        if reference and reference.startswith("#/"):
            target = document
            for component in reference[2:].split("/"):
                target = target[component.replace("~1", "/").replace("~0", "~")]
            references.append(reference)
        for nested in value.values():
            inspect(nested)
    elif isinstance(value, list):
        for nested in value:
            inspect(nested)


inspect(document)
paths = document["paths"]
schemas = document["components"]["schemas"]
assert paths["/api/org/v1/auth/logout"]["post"]["security"] == [{"OrgBearerAuth": []}]
assert paths["/api/org/v1/auth/me"]["get"]["responses"]["200"]["$ref"].endswith("/OrgProfile")
assert paths["/api/org/v1/dashboard"]["get"]["responses"]["200"]["$ref"].endswith("/OrgDashboard")
assert schemas["OrgDashboard"]["properties"]["scope"]["enum"] == ["organization", "classes"]
assert {"scope", "generatedAt", "learningStudents", "classActivity", "recentWorks"} <= set(schemas["OrgDashboard"]["required"])
assert {"classId", "activeWeek", "completedLessons", "totalLessons"} <= set(schemas["OrgClassActivity"]["required"])
assert "members" not in schemas["OrgDashboard"]["properties"]
assert paths["/api/org/v1/operations/{requestKey}"]["get"]["security"] == [{"OrgBearerAuth": []}]
assert paths["/api/org/v1/works/{workID}/preview"]["get"]["security"] == [{"OrgBearerAuth": []}]
assert "password" in schemas["OrgMemberInput"]["required"]
assert schemas["OrgMemberInput"]["properties"]["password"]["writeOnly"]
assert schemas["OrgMemberInput"]["properties"]["title"]["maxLength"] == 40
assert schemas["OrgCourseInput"]["properties"]["lessons"]["maxItems"] == 100
assert "expectedUpdatedAt" in schemas["OrgCourseInput"]["properties"]
assert "expectedGuardian" in schemas["OrgGuardianInput"]["properties"]
assert "expectedReviewedAt" in schemas["ReviewSubmissionInput"]["properties"]
assert schemas["OrgAssignmentInput"]["properties"]["title"]["maxLength"] == 80
assert schemas["OrgSettingsInput"]["properties"]["contact"]["maxLength"] == 30
assert schemas["OrgOperation"]["properties"]["status"]["enum"] == ["succeeded"]
assert paths["/api/v1/series/{seriesID}"]["get"]["security"] == [{"BearerAuth": []}]
assert {"workOrder", "expectedUpdatedAt"} <= set(schemas["SeriesPatch"]["properties"])
assert "expectedUpdatedAt" in schemas["BookPatch"]["properties"]
assert "expectedUpdatedAt" in schemas["PatchWorkInput"]["properties"]
assert schemas["CreatedCharacter"]["allOf"][1]["required"] == ["bookUpdatedAt"]
assert schemas["ToolRunInput"]["properties"]["requestKey"]["maxLength"] == 100
assert any(item.get("name") == "requestKey" for item in paths["/api/v1/jobs"]["get"]["parameters"])
assert any(item.get("name") == "X-Worker-Lease" and item["required"] for item in paths["/internal/jobs/{jobID}/process"]["post"]["parameters"])
for path in [
    "/api/public/v1/community/publications",
    "/api/public/v1/community/publications/{publicationID}",
    "/api/public/v1/community/publications/{publicationID}/comments",
    "/api/public/v1/community/series/{seriesID}",
    "/api/public/v1/cms/topics",
    "/api/public/v1/cms/topics/{topicID}",
    "/api/v1/community/favorites",
    "/api/v1/community/reports",
    "/api/v1/me/reading-progress/{publicationID}",
    "/api/admin/v1/publications/{publicationID}",
    "/api/admin/v1/reviews",
    "/api/admin/v1/reports",
]:
    assert "503" in paths[path]["get"]["responses"], path
assert paths["/api/v1/me/reading-progress/{publicationID}"]["get"]["security"] == [{"BearerAuth": []}]
assert paths["/api/admin/v1/publications/{publicationID}"]["get"]["security"] == [{"AdminBearerAuth": []}]
for path in ["/api/v1/works/{workID}", "/api/v1/works/{workID}/video", "/api/v1/cards/{workID}", "/api/v1/catalog/card-themes", "/api/admin/v1/card-themes", "/api/admin/v1/card-themes/{themeID}/versions"]:
    assert "503" in paths[path]["get"]["responses"], path
assert paths["/api/admin/v1/card-themes/{themeID}/versions"]["get"]["security"] == [{"AdminBearerAuth": []}]
assert "null" in schemas["VideoProject"]["properties"]["shots"]["type"]
for prefix, security in [("/api/v1/media", "BearerAuth"), ("/api/admin/v1/media", "AdminBearerAuth"), ("/api/org/v1/media", "OrgBearerAuth")]:
    for suffix in ["/assets/{assetID}/content", "/assets/{assetID}/thumb", "/artworks/{filename}"]:
        for method in ["get", "head"]:
            operation = paths[prefix + suffix][method]
            assert operation["security"] == [{security: []}]
            assert {"401", "404", "503"} <= set(operation["responses"])
for suffix in ["/assets/{assetID}/content", "/assets/{assetID}/thumb", "/artworks/{filename}"]:
    assert paths["/api/public/v1" + suffix]["get"]["security"] == []
for path in ["/api/v1/works/{workID}/notary", "/api/v1/print/products", "/api/v1/me/addresses", "/api/v1/print/orders", "/api/v1/print/orders/{printOrderID}"]:
    assert paths[path]["get"]["security"] == [{"BearerAuth": []}]
    assert {"401", "503"} <= set(paths[path]["get"]["responses"])
assert paths["/api/v1/works/{workID}/notary/certificate"]["post"]["security"] == [{"BearerAuth": []}]
assert paths["/api/v1/works/{workID}/notary/certificate"]["get"]["deprecated"]
assert paths["/api/public/v1/notary/{certificateNo}"]["get"]["security"] == []
assert "503" in paths["/api/public/v1/notary/{certificateNo}"]["get"]["responses"]
assert {"409", "503"} <= set(paths["/api/v1/print/orders"]["post"]["responses"])
assert any(item.get("name") == "requestKey" for item in paths["/api/v1/print/orders"]["get"]["parameters"])
assert schemas["PrintOrderInput"]["properties"]["requestKey"]["maxLength"] == 80
assert {"publicationId", "amountCents", "updatedAt"} <= set(schemas["PrintOrder"]["required"])
assert paths["/api/admin/v1/print/orders"]["get"]["security"] == [{"AdminBearerAuth": []}]
assert {"401", "403", "503"} <= set(paths["/api/admin/v1/print/orders"]["get"]["responses"])
for path, security in [
    ("/api/admin/v1/dashboard", "AdminBearerAuth"),
    ("/api/admin/v1/analytics", "AdminBearerAuth"),
    ("/api/admin/v1/learning-analytics", "AdminBearerAuth"),
    ("/api/admin/v1/learning-analytics/export", "AdminBearerAuth"),
    ("/api/org/v1/dashboard", "OrgBearerAuth"),
    ("/api/org/v1/learning/export", "OrgBearerAuth"),
]:
    operation = paths[path]["get"]
    assert operation["security"] == [{security: []}]
    assert {"401", "403", "503"} <= set(operation["responses"]), path
for path in ["/api/admin/v1/learning-analytics/export", "/api/org/v1/learning/export"]:
    assert "409" in paths[path]["get"]["responses"]
assert paths["/metrics"]["get"]["security"] == []
assert "503" in paths["/metrics"]["get"]["responses"]
assert "text/plain" in paths["/metrics"]["get"]["responses"]["200"]["content"]
assert "AdminAnalytics" in paths["/api/admin/v1/analytics"]["get"]["responses"]["200"]["content"]["application/json"]["schema"]["allOf"][1]["properties"]["data"]["$ref"]
assert schemas["AdminAnalytics"]["properties"]["cohorts"]["minItems"] == 14
assert schemas["AdminAnalytics"]["properties"]["cohorts"]["maxItems"] == 14
assert {"d1Ready", "d7Ready", "newUsers"} <= set(schemas["AdminCohortPoint"]["required"])
assert "durationSamples" in schemas["AdminAnalytics"]["required"]
assert "durationSamples" in schemas["AdminCostBreakdown"]["required"]
assert "actor" not in schemas["AdminLearningAnalytics"]["properties"]
for name in ["AdminDashboardJob", "AdminDashboardAudit"]:
    assert schemas[name]["additionalProperties"] is False
    assert not {"ownerId", "actorId", "resourceId", "before", "after", "ip", "requestId", "input", "output"} & set(schemas[name]["properties"])
for path in [
    "/api/admin/v1/users", "/api/admin/v1/users/{userID}",
    "/api/admin/v1/users/{userID}/sessions", "/api/admin/v1/admins",
    "/api/admin/v1/organizations", "/api/admin/v1/course-schools",
    "/api/admin/v1/works", "/api/admin/v1/works/{workID}",
    "/api/admin/v1/works/trash", "/api/admin/v1/series",
]:
    operation = paths[path]["get"]
    assert operation["security"] == [{"AdminBearerAuth": []}]
    assert {"401", "403", "503"} <= set(operation["responses"]), path
assert {"user", "account", "workCount", "publishedWorks"} <= set(schemas["AdminUserDirectoryRow"]["required"])
assert "password" not in schemas["AdminUserDirectoryRow"]["properties"]
assert schemas["AdminUserSession"]["additionalProperties"] is False
assert not {"accessToken", "refreshToken", "accessJti", "refreshJti"} & set(schemas["AdminUserSession"]["properties"])
assert "sort" not in schemas["AdminSeriesMetadata"]["required"]
assert {"document", "video", "cardSet", "publication", "publicPublicationId"} <= set(schemas["AdminWorkDetail"]["properties"])
assert "works.preview" in schemas["AdminWorkDetail"]["properties"]["publication"]["description"] or "预览权限" in schemas["AdminWorkDetail"]["properties"]["publication"]["description"]
for path in ["/api/admin/v1/jobs", "/api/admin/v1/jobs/{jobID}"]:
    operation = paths[path]["get"]
    assert operation["security"] == [{"AdminBearerAuth": []}]
    assert {"401", "403", "503"} <= set(operation["responses"])
assert "当前管理员" in paths["/api/admin/v1/jobs"]["get"]["description"]
assert "requestKey 按当前管理员隔离" in paths["/api/admin/v1/jobs/{jobID}/retry"]["post"]["description"]
for path in ["/api/org/v1/works", "/api/org/v1/works/{workID}/preview", "/api/org/v1/works/featured", "/api/org/v1/quota"]:
    operation = paths[path]["get"]
    assert operation["security"] == [{"OrgBearerAuth": []}]
    assert {"401", "403", "503"} <= set(operation["responses"])
assert schemas["OrgQuota"]["properties"]["scope"]["enum"] == ["organization", "teacher"]
assert {"scope", "allocations", "remaining"} <= set(schemas["OrgQuota"]["required"])
assert "password" not in schemas["OrgQuota"]["properties"]
for path in [
    "/api/v1/presets", "/api/v1/catalog/voices", "/api/v1/catalog/music", "/api/v1/catalog/styles",
    "/api/v1/billing/ledger", "/api/v1/billing/invites",
    "/api/v1/billing/free-quota", "/api/v1/me/deletion", "/api/v1/me/guardian-consent", "/api/v1/me/activity-signups",
]:
    operation = paths[path]["get"]
    assert operation["security"] == [{"BearerAuth": []}]
    assert {"200", "401", "503"} <= set(operation["responses"]), path
for path in [
    "/api/admin/v1/ai/providers", "/api/admin/v1/ai/models", "/api/admin/v1/ai/catalog", "/api/admin/v1/ai/presets",
    "/api/admin/v1/pricing/versions", "/api/admin/v1/points/users/{userID}/ledger", "/api/admin/v1/invites",
    "/api/admin/v1/moderation", "/api/admin/v1/tags", "/api/admin/v1/tags/{tagID}/suggested-works",
    "/api/admin/v1/points/reconciliation",
]:
    operation = paths[path]["get"]
    assert operation["security"] == [{"AdminBearerAuth": []}]
    assert {"200", "401", "403", "503"} <= set(operation["responses"]), path
assert any(item.get("name") == "type" and item["schema"]["default"] == "all" for item in paths["/api/v1/billing/ledger"]["get"]["parameters"])
assert {"401", "404", "503"} <= set(paths["/api/admin/v1/points/users/{userID}/ledger"]["get"]["responses"])
assert "invitedBy" in schemas["User"]["properties"]
assert "独立" in schemas["RegisterInput"]["properties"]["inviteCode"]["description"]
assert {"200", "401", "404", "503"} <= set(paths["/api/public/v1/cms/activities/{activityID}/competition"]["get"]["responses"])
editor_save = paths["/api/v1/works/{workID}/editor"]["put"]
assert editor_save["security"] == [{"BearerAuth": []}]
assert {"200", "400", "401", "403", "404", "409", "503"} <= set(editor_save["responses"])
assert editor_save["responses"]["200"]["$ref"].endswith("/EditorSaveResult")
assert {"revision", "updatedAt"} == set(schemas["EditorSaveResult"]["required"])
assert schemas["EditorSaveResult"]["additionalProperties"] is False
assert "原输入" in editor_save["description"] and "1504" in editor_save["description"] and "1507" in editor_save["description"]
for path, method in [
    ("/api/v1/works/{workID}/versions", "post"),
    ("/api/v1/works/{workID}/versions/{versionID}/restore", "post"),
    ("/api/v1/works/{workID}/pages", "post"),
    ("/api/v1/works/{workID}/pages/{pageID}", "delete"),
    ("/api/v1/works/{workID}/editor/commands/{requestKey}", "get"),
]:
    operation = paths[path][method]
    assert operation["security"] == [{"BearerAuth": []}]
    assert {"400", "401", "403", "404", "409", "503"} <= set(operation["responses"]), path
assert {"expectedRevision", "requestKey"} <= set(schemas["EditorMutationOptions"]["properties"])
assert {"expectedRevision", "requestKey"} <= set(schemas["AddPageInput"]["properties"])
assert schemas["EditorCommandResult"]["additionalProperties"] is False
assert not {"digest", "inputHash", "ownerId"} & set(schemas["EditorCommandResult"]["properties"])
assert schemas["EditorCommandResult"]["properties"]["operation"]["enum"] == ["create_version", "restore_version", "add_page", "delete_page"]
assert paths["/api/v1/works/{workID}/versions/{versionID}/restore"]["post"]["requestBody"]["required"] is False
assert {"401", "403", "404", "503"} <= set(paths["/api/v1/works/{workID}/versions/{versionID}/diff"]["get"]["responses"])
assert "合计最多60项" in paths["/api/v1/works/{workID}/versions/{versionID}/diff"]["get"]["description"]
for path,method,auth in [
    ("/api/v1/works/{workID}/publish","post","BearerAuth"),
    ("/api/v1/works/{workID}/unpublish","post","BearerAuth"),
    ("/api/v1/works/{workID}/publication-commands/{requestKey}","get","BearerAuth"),
    ("/api/admin/v1/works/{workID}/publication-commands/{requestKey}","get","AdminBearerAuth"),
    ("/api/admin/v1/reviews/{reviewID}/approve","post","AdminBearerAuth"),
    ("/api/admin/v1/reviews/{reviewID}/reject","post","AdminBearerAuth"),
]:
    operation=paths[path][method]
    assert operation["security"]==[{auth:[]}]
    assert {"400","401","403","409","503"}<=set(operation["responses"]),path
assert "HTTP不等待供应商" in paths["/api/v1/works/{workID}/publish"]["post"]["description"]
assert {"machineStatus","machineTaskId"}<=set(schemas["PublicationReview"]["properties"])
assert schemas["PublicationCommandResult"]["additionalProperties"] is False
assert not {"digest","inputHash","principalKind","actorId"}&set(schemas["PublicationCommandResult"]["properties"])
assert {"requestKey","expectedRevision","expectedUpdatedAt"}<=set(schemas["PublicationOptions"]["properties"])
assert paths["/api/v1/works/{workID}/publish"]["post"]["responses"]["202"]["$ref"].endswith("/PublishResult")
for path in [
    "/api/admin/v1/works/{workID}/takedown", "/api/admin/v1/works/{workID}/restore",
    "/api/admin/v1/works/batch/takedown", "/api/admin/v1/works/batch/restore",
    "/api/admin/v1/reports/{reportID}/resolve", "/api/admin/v1/reports/batch",
]:
    operation = paths[path]["post"]
    assert operation["security"] == [{"AdminBearerAuth": []}]
    assert {"400", "401", "403", "409", "503"} <= set(operation["responses"]), path
    assert "事务" in operation["description"] and "原" in operation["description"], path
assert {"requestKey", "publicationId", "expectedUpdatedAt"} <= set(schemas["WorkModerationRequest"]["properties"])
assert {"requestKey", "publicationId", "expectedUpdatedAt"} <= set(schemas["ReportResolutionRequest"]["properties"])
assert "requestKey" in schemas["ReportResolutionBatchRequest"]["properties"]
assert schemas["ReportResolutionBatchRequest"]["properties"]["reportIds"]["maxItems"] == 100
assert schemas["AdminWorkBatchRequest"]["properties"]["workIds"]["maxItems"] == 50
assert schemas["ContentModerationCommandResult"]["additionalProperties"] is False
assert {"requestKey", "operation", "targetIds", "updatedAt"} == set(schemas["ContentModerationCommandResult"]["required"])
assert not {"digest", "inputHash", "actorId", "subjectIds", "workIds"} & set(schemas["ContentModerationCommandResult"]["properties"])
assert {"400", "401", "403", "503"} <= set(paths["/api/admin/v1/moderation-commands/{requestKey}"]["get"]["responses"])
auth_boundaries = [
    ("/api/admin/v1/auth/login", "post", None, "AdminLoginResult"),
    ("/api/admin/v1/auth/refresh", "post", None, "AdminSession"),
    ("/api/admin/v1/auth/me", "get", "AdminBearerAuth", "AdminProfile"),
    ("/api/admin/v1/auth/logout", "post", "AdminBearerAuth", "AdminSignedOut"),
    ("/api/admin/v1/auth/mfa/status", "get", "AdminBearerAuth", "AdminMFAStatus"),
    ("/api/admin/v1/auth/mfa/begin", "post", "AdminBearerAuth", "AdminMFASetup"),
    ("/api/admin/v1/auth/mfa/disable", "post", "AdminBearerAuth", "AdminMFAStatus"),
    ("/api/admin/v1/auth/mfa/enrollments/{enrollmentID}", "get", "AdminMFAEnrollmentBearerAuth", "AdminMFAStatus"),
    ("/api/admin/v1/auth/mfa/enrollments/{enrollmentID}/confirm", "post", "AdminMFAEnrollmentBearerAuth", "AdminMFAStatus"),
]
for path, method, auth, response_name in auth_boundaries:
    operation = paths[path][method]
    assert operation["security"] == ([{auth: []}] if auth else []), path
    assert {"200", "401", "503"} <= set(operation["responses"]), path
    assert operation["responses"]["200"]["$ref"].endswith("/" + response_name), path
    for response in operation["responses"].values():
        reference = response["$ref"].split("/")[-1]
        headers = document["components"]["responses"][reference]["headers"]
        assert headers["Cache-Control"]["schema"]["const"] == "private, no-store", path
        assert headers["Pragma"]["schema"]["const"] == "no-cache", path

enrollment_usage = set()
for path, item in paths.items():
    for method in ["get", "post", "put", "patch", "delete", "head", "options"]:
        for requirement in item.get(method, {}).get("security", []):
            if "AdminMFAEnrollmentBearerAuth" in requirement:
                enrollment_usage.add((path, method))
assert enrollment_usage == {
    ("/api/admin/v1/auth/mfa/enrollments/{enrollmentID}", "get"),
    ("/api/admin/v1/auth/mfa/enrollments/{enrollmentID}/confirm", "post"),
}
scheme = document["components"]["securitySchemes"]["AdminMFAEnrollmentBearerAuth"]
assert scheme["type"] == "http" and scheme["scheme"] == "bearer" and scheme["bearerFormat"] == "JWT"
assert "admin-mfa-enrollment" in scheme["description"]
assert schemas["AdminLoginResult"]["oneOf"] == [
    {"$ref": "#/components/schemas/AdminSession"},
    {"$ref": "#/components/schemas/AdminMFASetupResponse"},
]
assert schemas["AdminMFASetupResponse"]["additionalProperties"] is False
assert set(schemas["AdminMFASetupResponse"]["required"]) == {"mfaSetup"}
assert set(schemas["AdminMFASetupResponse"]["properties"]) == {"mfaSetup"}
assert schemas["AdminSession"]["additionalProperties"] is False
assert set(schemas["AdminSession"]["required"]) == {"accessToken", "refreshToken", "expiresAt", "admin", "permissions"}
assert "mfaSetup" not in schemas["AdminSession"]["properties"]
assert schemas["AdminMFASetup"]["additionalProperties"] is False
assert set(schemas["AdminMFASetup"]["required"]) == {"enrollmentId", "token", "secret", "account", "issuer", "expiresAt"}
assert set(schemas["AdminMFASetup"]["properties"]) == set(schemas["AdminMFASetup"]["required"])
assert schemas["AdminMFASetup"]["x-totp"] == {"algorithm": "SHA1", "digits": 6, "periodSeconds": 30, "windowSteps": 1, "enrollmentTtlSeconds": 600, "maxFailedAttempts": 5}
assert schemas["AdminMFASetup"]["properties"]["secret"]["readOnly"] is True
assert schemas["AdminMFASetup"]["properties"]["secret"]["minLength"] == 32
assert schemas["AdminMFAStatus"]["additionalProperties"] is False
assert set(schemas["AdminMFAStatus"]["required"]) == {"enabled", "required", "needsMigration"}
assert schemas["AdminMFAStatus"]["properties"]["enrollmentStatus"]["enum"] == ["pending", "consumed", "canceled", "expired"]
assert not {"secret", "token", "ciphertext", "password", "code", "digest", "inputHash", "requestHash", "tokenHash", "accessToken", "refreshToken", "admin", "permissions"} & set(schemas["AdminMFAStatus"]["properties"])
assert schemas["AdminAccount"]["properties"]["twoFactorMode"]["enum"] == ["off", "enrollment", "totp"]
assert "requestKey" in schemas["AdminLoginInput"]["properties"] and "requestKey" not in schemas["AdminLoginInput"]["required"]
assert schemas["AdminMFARequestKey"]["maxLength"] == 100
assert schemas["AdminMFACode"]["pattern"] == "^[0-9]{6}$" and schemas["AdminMFACode"]["writeOnly"] is True
assert schemas["AdminMFAConfirmInput"]["required"] == ["code"]
assert {"password", "code", "reason"} == set(schemas["AdminMFADisableInput"]["required"])
assert schemas["AdminMFADisableInput"]["properties"]["reason"]["maxLength"] == 200
assert {"400", "401", "409", "429", "503"} <= set(paths["/api/admin/v1/auth/mfa/enrollments/{enrollmentID}/confirm"]["post"]["responses"])
assert {"400", "401", "403", "409", "429", "503"} <= set(paths["/api/admin/v1/auth/mfa/disable"]["post"]["responses"])
content_query = paths["/api/v1/content-commands/{requestKey}"]["get"]
assert content_query["security"] == [{"BearerAuth": []}]
assert {"200", "400", "401", "403", "409", "503"} <= set(content_query["responses"])
assert content_query["responses"]["200"]["$ref"].endswith("/ContentCommandResult")
assert document["components"]["responses"]["ContentCommandResult"]["headers"]["Cache-Control"]["schema"]["const"] == "private, no-store"
assert schemas["ContentCommandResult"]["additionalProperties"] is False
assert set(schemas["ContentCommandResult"]["required"]) == {"requestKey", "operation", "changed", "updatedAt"}
assert set(schemas["ContentCommandResult"]["properties"]["operation"]["enum"]) == {
    "create_work", "patch_work", "delete_work", "restore_work", "purge_work", "duplicate_work",
    "create_series", "patch_series", "reorder_series", "patch_book", "add_character", "delete_character", "use_library_character",
    "create_library_character", "patch_library_character", "delete_library_character", "restore_library_character", "duplicate_library_character",
    "curate_work", "curate_series", "create_video", "patch_video", "create_card_set", "patch_card_set", "patch_card", "add_card", "delete_card",
    "upsert_card_theme", "delete_card_theme",
}
assert {"work", "book", "document", "series", "video", "cardSet", "character", "libraryCharacter", "card", "cardTheme", "cardId", "themeId"} <= set(schemas["ContentCommandResult"]["properties"])
assert not {"digest", "inputHash", "ownerId", "actorKind", "actorId", "workIds"} & set(schemas["ContentCommandResult"]["properties"])
for path, method, success in [
    ("/api/v1/works", "post", "201"), ("/api/v1/works/{workID}", "patch", "200"),
    ("/api/v1/works/{workID}", "delete", "200"), ("/api/v1/works/{workID}/duplicate", "post", "201"),
    ("/api/v1/works/{workID}/restore", "post", "200"), ("/api/v1/works/{workID}/purge", "delete", "200"),
    ("/api/v1/works/{workID}/book", "patch", "200"), ("/api/v1/works/{workID}/characters", "post", "201"),
    ("/api/v1/works/{workID}/characters/{characterID}", "delete", "200"),
    ("/api/v1/series", "post", "201"), ("/api/v1/series/{seriesID}", "patch", "200"),
    ("/api/v1/series/{seriesID}/reorder", "post", "200"), ("/api/v1/characters/{characterID}/use", "post", "200"),
]:
    operation = paths[path][method]
    assert operation["security"] == [{"BearerAuth": []}], path
    assert {success, "400", "401", "403", "409", "503"} <= set(operation["responses"]), path
for name in ["CreateWorkInput", "PatchWorkInput", "BookPatch", "SeriesPatch", "ContentSeriesInput", "ContentSeriesReorderInput", "ContentOperationOptions"]:
    assert "requestKey" in schemas[name]["properties"] and "requestKey" not in schemas[name].get("required", []), name
assert "expectedUpdatedAt" in schemas["ContentSeriesReorderInput"]["properties"]
assert schemas["ContentRequestKey"]["minLength"] == 8 and schemas["ContentRequestKey"]["maxLength"] == 100
for path, method in [
    ("/api/v1/works/{workID}", "delete"), ("/api/v1/works/{workID}/duplicate", "post"),
    ("/api/v1/works/{workID}/restore", "post"), ("/api/v1/works/{workID}/purge", "delete"),
    ("/api/v1/works/{workID}/characters/{characterID}", "delete"),
]:
    assert paths[path][method]["requestBody"]["required"] is False

admin_content_query = paths["/api/admin/v1/content-commands/{requestKey}"]["get"]
assert admin_content_query["security"] == [{"AdminBearerAuth": []}]
assert {"200", "400", "401", "403", "409", "503"} <= set(admin_content_query["responses"])
assert admin_content_query["responses"]["200"]["$ref"].endswith("/ContentCommandResult")
assert all(permission in admin_content_query["description"] for permission in ["works.write", "works.preview", "ai.write", "MFA"])
for path, method, success, auth in [
    ("/api/v1/characters", "post", "201", "BearerAuth"),
    ("/api/v1/characters/{characterID}", "patch", "200", "BearerAuth"),
    ("/api/v1/characters/{characterID}", "delete", "200", "BearerAuth"),
    ("/api/v1/characters/{characterID}/versions/{versionID}/restore", "post", "200", "BearerAuth"),
    ("/api/v1/characters/{characterID}/duplicate", "post", "201", "BearerAuth"),
    ("/api/v1/videos", "post", "201", "BearerAuth"),
    ("/api/v1/works/{workID}/video", "patch", "200", "BearerAuth"),
    ("/api/v1/cards", "post", "201", "BearerAuth"),
    ("/api/v1/cards/{workID}", "patch", "200", "BearerAuth"),
    ("/api/v1/cards/{workID}/cards", "post", "201", "BearerAuth"),
    ("/api/v1/cards/{workID}/cards/{cardID}", "patch", "200", "BearerAuth"),
    ("/api/v1/cards/{workID}/cards/{cardID}", "delete", "200", "BearerAuth"),
    ("/api/admin/v1/works/{workID}", "patch", "200", "AdminBearerAuth"),
    ("/api/admin/v1/series/{seriesID}", "patch", "200", "AdminBearerAuth"),
    ("/api/admin/v1/card-themes", "post", "200", "AdminBearerAuth"),
    ("/api/admin/v1/card-themes/{themeID}", "patch", "200", "AdminBearerAuth"),
    ("/api/admin/v1/card-themes/{themeID}", "delete", "200", "AdminBearerAuth"),
]:
    operation = paths[path][method]
    assert operation["security"] == [{auth: []}], path
    assert {success, "400", "401", "403", "409", "503"} <= set(operation["responses"]), path
for name in ["VideoCreateInput", "VideoProjectPatch", "CardSetInput", "CardSetPatch", "CardPatch", "CardThemeInput", "AdminWorkPatch", "AdminSeriesPatch"]:
    assert "requestKey" in schemas[name]["properties"] and "requestKey" not in schemas[name].get("required", []), name
for name in ["VideoProjectPatch", "CardSetPatch", "CardPatch", "CardThemeInput", "AdminWorkPatch", "AdminSeriesPatch"]:
    assert schemas[name]["properties"]["expectedUpdatedAt"]["format"] == "date-time", name
assert {item["$ref"] for item in schemas["LibraryCommandInput"]["allOf"]} == {"#/components/schemas/CharacterInput", "#/components/schemas/ContentOperationOptions"}
assert schemas["LibraryCharacter"]["additionalProperties"] is False
assert {"id", "ownerId", "version", "useCount", "createdAt", "updatedAt"} <= set(schemas["LibraryCharacter"]["required"])
assert schemas["CharacterVersion"]["properties"]["snapshot"]["$ref"].endswith("/LibraryCharacter")
assert schemas["CardSet"]["additionalProperties"] is False
assert {"set", "theme", "cards"} == set(schemas["CreatorCardProject"]["required"])
assert schemas["CreatorCardProject"]["properties"]["set"]["$ref"].endswith("/CardSet")
assert {"ownerId", "createdAt", "updatedAt"} <= set(schemas["Card"]["required"])
assert paths["/api/v1/cards/{workID}"]["patch"]["responses"]["200"]["$ref"].endswith("/CreatorCardProject")
assert paths["/api/v1/works/{workID}/video"]["patch"]["responses"]["200"]["$ref"].endswith("/CreatorVideo")
for path, method in [
    ("/api/v1/characters/{characterID}", "delete"),
    ("/api/v1/characters/{characterID}/versions/{versionID}/restore", "post"),
    ("/api/v1/characters/{characterID}/duplicate", "post"),
    ("/api/v1/cards/{workID}/cards", "post"), ("/api/v1/cards/{workID}/cards/{cardID}", "delete"),
    ("/api/admin/v1/card-themes/{themeID}", "delete"),
]:
    assert paths[path][method]["requestBody"]["required"] is False, path
source_stamp = schemas["AdminJob"]["properties"]["creativeSourceStamp"]
assert source_stamp["readOnly"] is True and source_stamp["pattern"] == "^[a-f0-9]{64}$"
assert "creativeSourceStamp" not in schemas["AdminJob"]["required"]
assert "creativeSourceStamp" not in schemas["NotificationBroadcast"]["properties"]
assert schemas["GenerationJob"]["allOf"] == [{"$ref": "#/components/schemas/AdminJob"}]
assert paths["/api/v1/jobs/{jobID}"]["get"]["responses"]["200"]["$ref"].endswith("/GenerationJob")
assert paths["/api/v1/jobs"]["get"]["responses"]["200"]["$ref"].endswith("/GenerationJobList")

member_query = paths["/api/org/v1/member-commands/{requestKey}"]["get"]
assert member_query["security"] == [{"OrgBearerAuth": []}]
assert {"200", "400", "401", "403", "404", "503"} <= set(member_query["responses"])
assert "members.write" in member_query["description"]
assert member_query["responses"]["200"]["$ref"].endswith("/OrgMemberProfile")
assert set(schemas["OrgMemberProfile"]["required"]) == {"member", "user"}
assert schemas["OrgMemberProfile"]["additionalProperties"] is False
assert not {"password", "passwordHash", "authVersion", "result", "digest"} & set(schemas["OrgMember"]["properties"])
assert schemas["OrgOperation"]["additionalProperties"] is False
assert not {"result", "digest", "password", "content"} & set(schemas["OrgOperation"]["properties"])
assert {"member.status", "member.guardian", "assignment.review", "featured.set", "featured.remove", "settings.update"} <= set(schemas["OrgOperation"]["properties"]["kind"]["enum"])
for path, method, success in [
    ("/api/org/v1/members", "post", "201"), ("/api/org/v1/members/import", "post", "200"),
    ("/api/org/v1/members/{memberID}/status", "patch", "200"), ("/api/org/v1/members/{memberID}/guardian", "patch", "200"),
    ("/api/org/v1/classes", "post", "201"), ("/api/org/v1/assignments", "post", "201"),
    ("/api/org/v1/submissions/{submissionID}/review", "post", "200"), ("/api/org/v1/works/{workID}/feature", "post", "200"),
    ("/api/org/v1/works/{workID}/feature", "delete", "200"), ("/api/org/v1/settings", "patch", "200"),
]:
    operation = paths[path][method]
    assert operation["security"] == [{"OrgBearerAuth": []}], path
    assert {success, "400", "401", "403", "409", "503"} <= set(operation["responses"]), path
for name in ["OrgMemberStatusInput", "OrgGuardianInput", "OrgSettingsInput", "ReviewSubmissionInput", "InstitutionFeaturedInput"]:
    assert "requestKey" in schemas[name]["properties"] and "requestKey" not in schemas[name].get("required", []), name
assert schemas["OrgClassGroup"]["additionalProperties"] is False
assert "updatedAt" not in schemas["OrgClassGroup"]["properties"]
assert schemas["OrgMemberImportResult"]["additionalProperties"] is False
assert schemas["OrgMemberImportResult"]["properties"]["created"]["maxItems"] == 100
for path, method in [
    ("/api/v1/me/assignments/{assignmentID}/submissions", "post"),
    ("/api/v1/me/course-progress/{courseID}/lessons/{lessonID}/complete", "post"),
    ("/api/v1/me/course-progress/{courseID}/lessons/{lessonID}/complete", "delete"),
]:
    operation = paths[path][method]
    assert operation["security"] == [{"BearerAuth": []}]
    assert {"200", "400", "401", "403", "404", "503"} <= set(operation["responses"])
assert "requestKey" not in schemas["StudentSubmissionInput"]["properties"]

assert paths["/api/org/v1/courses"]["post"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgCourseCreateInput")
assert paths["/api/org/v1/courses/{courseID}"]["patch"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgCourseUpdateInput")
assert paths["/api/org/v1/templates"]["post"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgTemplateCreateInput")
assert paths["/api/org/v1/templates/{templateID}"]["patch"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgTemplateUpdateInput")
assert paths["/api/org/v1/exhibitions"]["post"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgExhibitionCreateInput")
assert paths["/api/org/v1/exhibitions/{exhibitionID}"]["patch"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgExhibitionUpdateInput")
assert paths["/api/org/v1/exhibitions/{exhibitionID}"]["delete"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].endswith("/OrgExhibitionDeleteInput")
assert schemas["OrgCourseInput"]["additionalProperties"] is False
assert schemas["OrgTemplateInput"]["additionalProperties"] is False
assert schemas["OrgExhibitionInput"]["additionalProperties"] is False
assert {"title", "requestKey"} <= set(schemas["OrgCourseInput"]["required"])
assert {"title", "requestKey"} <= set(schemas["OrgTemplateInput"]["required"])
assert {"title", "workIds", "startAt", "endAt", "requestKey"} <= set(schemas["OrgExhibitionInput"]["required"])
for name in ["OrgCourseUpdateInput", "OrgTemplateUpdateInput", "OrgExhibitionUpdateInput"]:
    update_schema = schemas[name]["allOf"][1]
    assert update_schema["required"] == ["expectedUpdatedAt"], name
assert set(schemas["OrgExhibitionDeleteInput"]["required"]) == {"requestKey", "expectedUpdatedAt"}
assert schemas["OrgExhibitionInput"]["properties"]["workIds"]["uniqueItems"] is True
allocate_responses = paths["/api/org/v1/quota/allocate"]["post"]["responses"]
assert allocate_responses["402"] == {"$ref": "#/components/responses/Error"}
assert document["components"]["responses"]["Error"]["content"]["application/json"]["schema"] == {"$ref": "#/components/schemas/ErrorEnvelope"}
legacy_receipt = schemas["OrgLegacyQuotaCommandReceipt"]
legacy_balance_fields = {"memberBalanceAfter", "teacherBalanceAfter", "usedPointsAfter", "remainingAfter"}
assert "scope" not in legacy_receipt["properties"]
assert legacy_balance_fields.isdisjoint(legacy_receipt["properties"])
assert "legacy" in legacy_receipt["required"]
assert legacy_receipt["properties"]["legacy"] == {"type": "boolean", "const": True}
organization_receipt = schemas["OrgOrganizationQuotaCommandReceipt"]
teacher_receipt = schemas["OrgTeacherQuotaCommandReceipt"]
assert organization_receipt["properties"]["scope"] == {"type": "string", "const": "organization"}
assert teacher_receipt["properties"]["scope"] == {"type": "string", "const": "teacher"}
assert legacy_balance_fields.intersection(organization_receipt["properties"]) == {"memberBalanceAfter", "remainingAfter", "usedPointsAfter"}
assert legacy_balance_fields.intersection(teacher_receipt["properties"]) == {"memberBalanceAfter", "remainingAfter", "teacherBalanceAfter"}
assert "teacherBalanceAfter" not in organization_receipt["properties"]
assert "usedPointsAfter" not in teacher_receipt["properties"]
assert {"memberBalanceAfter", "remainingAfter", "usedPointsAfter"} <= set(organization_receipt["required"])
assert {"memberBalanceAfter", "remainingAfter", "teacherBalanceAfter"} <= set(teacher_receipt["required"])

private_no_store_ref = {"$ref": "#/components/headers/PrivateNoStoreCacheControl"}
no_cache_pragma_ref = {"$ref": "#/components/headers/NoCachePragma"}
assert document["components"]["headers"]["PrivateNoStoreCacheControl"]["schema"]["const"] == "private, no-store"
assert document["components"]["headers"]["NoCachePragma"]["schema"]["const"] == "no-cache"
org_recovery_success_responses = {
    "/api/org/v1/curriculum-commands/{requestKey}": "OrgCurriculumCommandResult",
    "/api/org/v1/exhibition-commands/{requestKey}": "OrgExhibitionCommandResult",
    "/api/org/v1/quota/commands/{requestKey}": "OrgQuotaCommandResult",
}
for path, success_response_name in org_recovery_success_responses.items():
    operation = paths[path]["get"]
    assert operation["security"] == [{"OrgBearerAuth": []}], path
    assert {"200", "400", "401", "403", "404", "409", "503"} <= set(operation["responses"]), path
    assert operation["responses"]["200"] == {"$ref": f"#/components/responses/{success_response_name}"}, path
    for status, response in operation["responses"].items():
        if status != "200":
            assert response == {"$ref": "#/components/responses/OrgRecoveryError"}, (path, status)
    for response_name in [success_response_name, "OrgRecoveryError"]:
        response = document["components"]["responses"][response_name]
        assert response["headers"]["Cache-Control"] == private_no_store_ref, response_name
        assert response["headers"]["Pragma"] == no_cache_pragma_ref, response_name

quota_allocate_description = paths["/api/org/v1/quota/allocate"]["post"]["description"]
quota_recovery_description = paths["/api/org/v1/quota/commands/{requestKey}"]["get"]["description"]
for description in [quota_allocate_description, quota_recovery_description]:
    assert "目标成员及教师班级关系仍有效" not in description
    assert "冻结" in description
    assert "当前机构" in description
    assert "操作者" in description
    assert "登记会话" in description
assert "只在首次执行且尚未命中回执时校验" in quota_allocate_description
assert "目标成员后续停用、删除、调班" in quota_recovery_description
print(json.dumps({"openapi_local_references": len(references), "unique_yaml_keys": True, "org_response_contracts": True, "org_operation_contracts": True, "org_command_receipt_contracts": True, "org_recovery_no_store_contracts": True, "org_receipt_lifecycle_contracts": True, "creator_version_contracts": True, "community_read_contracts": True, "creative_read_contracts": True, "media_access_contracts": True, "delivery_contracts": True, "statistics_read_contracts": True, "platform_directory_contracts": True, "school_library_job_contracts": True, "configuration_activity_catalog_contracts": True, "editor_command_contracts": True, "editor_mutation_contracts": True, "admin_mfa_contracts": True, "admin_authentication_boundaries": True, "content_command_contracts": True, "institution_command_contracts": True}))
