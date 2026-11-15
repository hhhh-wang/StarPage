package identity

import (
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"
)

func TestSessionPairPreservesPrincipalBoundaryAndSessionID(t *testing.T) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	manager := NewTokenManager(hex.EncodeToString(secret), time.Hour, 24*time.Hour)
	for _, test := range []struct{ actor, kind, access, refresh string }{{"access", PrincipalUser, "access", "refresh"}, {"admin", PrincipalAdmin, "admin", "admin-refresh"}, {"org", PrincipalOrgAdmin, "org", "org-refresh"}} {
		t.Run(test.actor, func(t *testing.T) {
			organizationID := ""
			if test.actor == "org" {
				organizationID = "organization-test"
			}
			pair, access, err := manager.IssueSessionPair("principal-test", test.actor, "role-test", organizationID, "session-test", 7)
			if err != nil {
				t.Fatal(err)
			}
			refresh, err := manager.Parse(pair.RefreshToken)
			if err != nil {
				t.Fatal(err)
			}
			if access.Type != test.access || refresh.Type != test.refresh || access.SessionID != "session-test" || refresh.SessionID != access.SessionID || access.SessionVersion != 7 || refresh.SessionVersion != 7 || access.JTI == refresh.JTI {
				t.Fatal("令牌对没有保持会话与身份边界")
			}
			record := SessionRecord{ID: "session-test", Kind: test.kind, OrganizationID: organizationID, AccessJTI: access.JTI, RefreshJTI: refresh.JTI, ExpiresAt: time.Unix(refresh.ExpiresAt, 0)}
			switch test.kind {
			case PrincipalUser:
				record.UserID = access.Subject
			case PrincipalAdmin:
				record.AdminID = access.Subject
			case PrincipalOrgAdmin:
				record.OrgAdminID = access.Subject
			}
			if !record.Matches(access, time.Now()) || !record.Matches(refresh, time.Now()) {
				t.Fatal("有效会话未被识别")
			}
			for _, mutate := range []func(*Claims){func(c *Claims) { c.Subject = "foreign-principal" }, func(c *Claims) { c.SessionID = "foreign-session" }, func(c *Claims) { c.JTI = "foreign-jti" }, func(c *Claims) { c.Type = "foreign-type" }} {
				wrong := access
				mutate(&wrong)
				if record.Matches(wrong, time.Now()) {
					t.Fatal("会话接受了不同主体或令牌")
				}
			}
			if test.actor == "org" {
				wrong := access
				wrong.OrganizationID = "foreign-organization"
				if record.Matches(wrong, time.Now()) {
					t.Fatal("会话接受了不同机构")
				}
			}
			now := time.Now()
			record.RevokedAt = &now
			if record.Matches(access, now) || record.Matches(refresh, now) {
				t.Fatal("撤销未同时拒绝访问与刷新")
			}
		})
	}
	if _, _, err := manager.IssuePair("principal-test", "unexpected", "role-test", ""); err == nil {
		t.Fatal("未知身份类型被签发为用户会话")
	}
}

func TestLegacyUserSessionAndLoginAliasNormalization(t *testing.T) {
	now := time.Now()
	record := SessionRecord{ID: "legacy-session", UserID: "user-test", AccessJTI: "access-test", RefreshJTI: "refresh-test", ExpiresAt: now.Add(time.Hour)}
	if !record.Matches(Claims{Subject: "user-test", Type: "access", JTI: "access-test"}, now) {
		t.Fatal("旧用户会话被改写或丢弃")
	}
	if record.Matches(Claims{Subject: "user-test", Type: "org", JTI: "access-test", OrganizationID: "organization-test"}, now) {
		t.Fatal("旧用户会话被当作机构身份")
	}
	if LoginAliasKey(" Example@Invalid.Test ") != LoginAliasKey("example@invalid.test") || len(LoginAliasKey("example@invalid.test")) != 64 {
		t.Fatal("登录别名未稳定规范化")
	}
}
