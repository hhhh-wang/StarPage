package app

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/notary"
)

func TestKidsHomeOnlyPublicLowRiskRecommendations(t *testing.T) {
	s := publicCatalogFixture()
	for _, id := range []string{"good", "deleted", "risk", "personal"} {
		addCatalogWork(s, id)
	}
	when := time.Now()
	s.works["deleted"].DeletedAt = &when
	s.publications["risk"].Pages = []editor.Page{{Narration: "这是暴力内容"}}
	s.publications["personal"].Pages = []editor.Page{{Objects: []editor.CanvasObject{{Type: "text", Props: map[string]any{"text": "我的家庭住址"}}}}}
	s.courses = map[string]*education.Course{"public": {ID: "public", Status: "published", Lessons: []education.Lesson{{ID: "one"}}}, "school": {ID: "school", SchoolID: "org", Status: "published"}}
	s.tools = map[string]ai.ToolDefinition{"chat": {Key: "chat", Name: "故事助手", Enabled: true}, "tts": {Key: "tts", Enabled: false}, "doodle": {Key: "doodle", Enabled: true}}
	result := s.KidsHome()
	works := result["works"].([]PublicationCard)
	if len(works) != 1 || works[0].ID != "good" {
		t.Fatal("儿童推荐混入已删除或本地高风险文本")
	}
	courses := result["courses"].([]education.Course)
	if len(courses) != 1 || courses[0].ID != "public" || courses[0].Lessons != nil || courses[0].LessonCount != 1 {
		t.Fatal("儿童首页泄露校本课程或未使用公开摘要")
	}
	if tools := result["tools"].([]map[string]string); len(tools) != 1 || tools[0]["key"] != "chat" {
		t.Fatal("工具目录未尊重启用状态与入口范围")
	}
}

func TestAdminActivityListKeepsDraftsSeparateFromPublic(t *testing.T) {
	s := editorialServiceFixture()
	s.activities["draft"] = &cms.Activity{ID: "draft", Status: "draft"}
	if len(s.Activities()) != 1 || len(s.AdminActivities(identity.Actor{})) != 2 {
		t.Fatal("公开过滤破坏了管理端草稿列表")
	}
}

func TestVerifyNotaryStatusMetadataMissingAndUnavailableWork(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	s.works["work-test"].Status = "published"
	s.works["work-test"].OwnerName = "测试作者"
	s.publications["work-test"].Title = "测试作品"
	s.notaries = map[string]*notary.Record{}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	s.cfg.NotarySigningKey = hex.EncodeToString(key)
	record, err := s.CreateNotary("owner-test", "work-test")
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.VerifyNotary(record.CertificateNo)
	if err != nil || !result.Valid || !result.PublicationReadable {
		t.Fatal("签发后验证失败")
	}
	s.notaries[record.CertificateNo].Status = "revoked"
	result, _ = s.VerifyNotary(record.CertificateNo)
	if result.Valid || result.StatusValid {
		t.Fatal("撤销证书仍通过")
	}
	s.notaries[record.CertificateNo].Status = "active"
	s.notaries[record.CertificateNo].Title = "伪造标题"
	result, _ = s.VerifyNotary(record.CertificateNo)
	if result.Valid || result.MetadataMatches {
		t.Fatal("未签名标题与快照不一致却通过")
	}
	s.notaries[record.CertificateNo].Title = record.Title
	s.publications["work-test"].Status = "removed"
	result, _ = s.VerifyNotary(record.CertificateNo)
	if !result.Valid || result.PublicationReadable {
		t.Fatal("下架后的历史证书/阅读状态错误")
	}
	delete(s.publications, "work-test")
	result, _ = s.VerifyNotary(record.CertificateNo)
	if result.Valid || result.SnapshotAvailable || !strings.Contains(result.Message, "不可读取") {
		t.Fatal("快照缺失未区分")
	}
}

func TestNotaryLookupChoosesNewestActiveRecord(t *testing.T) {
	s := publicCatalogFixture()
	addCatalogWork(s, "work-test")
	now := time.Now()
	s.notaries = map[string]*notary.Record{"old": {CertificateNo: "old", WorkID: "work-test", Status: "active", IssuedAt: now.Add(-time.Hour)}, "new": {CertificateNo: "new", WorkID: "work-test", Status: "active", IssuedAt: now}, "revoked": {CertificateNo: "revoked", WorkID: "work-test", Status: "revoked", IssuedAt: now.Add(time.Hour)}}
	for i := 0; i < 10; i++ {
		record, err := s.GetNotary("owner-test", "work-test")
		if err != nil || record.CertificateNo != "new" {
			t.Fatal("未稳定返回最新有效存证")
		}
	}
}

func TestUnsupportedSMSPurposeAndProductionDoNotClaimDelivery(t *testing.T) {
	s := profileServiceFixture()
	s.cfg.Environment = "test"
	phone := "1" + strings.Repeat("0", 10)
	if _, err := s.SendSMSCode(phone, "unknown"); err == nil || len(s.smsCodes) != 0 {
		t.Fatal("未知用途创建验证码")
	}
	s.cfg.Environment = "production"
	if _, err := s.SendSMSCode(phone, "login"); err == nil || len(s.smsCodes) != 0 {
		t.Fatal("未接短信渠道却显示发送成功")
	}
	s.cfg.Environment = "test"
	if _, err := s.SendSMSCode(phone, "login"); err != nil || len(s.smsCodes) != 1 {
		t.Fatal("测试环境验证码不可用")
	}
	if _, err := s.SendSMSCode(phone, "login"); err == nil {
		t.Fatal("重发频率未限制")
	}
}
