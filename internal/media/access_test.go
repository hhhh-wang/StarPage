package media

import (
	"encoding/json"
	"testing"
)

func TestMediaAccessPublicSourcesExcludePendingDraftAndOrdinaryTextLinks(t *testing.T) {
	const source = "https://media.invalid/api/public/v1/assets/image/content"
	body := map[string]any{
		"assets":       map[string]any{"image": map[string]any{"asset": Asset{ID: "image", OwnerID: "owner", URL: source, Status: "ready"}, "storageKey": "image.png"}},
		"works":        map[string]any{"draft": map[string]any{"id": "draft", "ownerId": "owner", "type": "book", "status": "draft", "coverUrl": source}},
		"publications": map[string]any{"pending": map[string]any{"id": "pending", "workId": "draft", "authorId": "owner", "status": "pending", "coverUrl": source}},
		"articles":     map[string]any{"plain": map[string]any{"id": "plain", "status": "published", "content": "图片地址 " + source}},
	}
	encode := func() []byte {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	projection, err := BuildAccessProjection(encode())
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range projection.References {
		if ref.Scope == AccessPublic {
			t.Fatal("待审、草稿或普通文字授予了公开媒体访问", ref)
		}
	}
	body["articles"].(map[string]any)["plain"].(map[string]any)["content"] = `<p><img src="` + source + `"></p>`
	projection, err = BuildAccessProjection(encode())
	if err != nil {
		t.Fatal(err)
	}
	public := false
	for _, ref := range projection.References {
		public = public || ref.Scope == AccessPublic && ref.SourceType == "articles" && ref.ID == "image"
	}
	if !public {
		t.Fatal("已发布富文本的实际媒体引用没有进入公开范围")
	}
}

func TestMediaAccessGeneratedResultsAndHistoricalMediaKeepOriginalOwners(t *testing.T) {
	const source = "https://media.invalid/api/public/v1/artworks/art.svg"
	body, err := json.Marshal(map[string]any{
		"artworks": map[string]any{"art": map[string]any{"id": "art", "ownerId": "owner", "organizationId": "original-school", "url": source, "mimeType": "image/svg+xml"}},
		"jobsById": map[string]any{"job": map[string]any{"id": "job", "ownerId": "owner", "output": map[string]any{"images": []string{source}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	projection, err := BuildAccessProjection(body)
	if err != nil || len(projection.Resources) != 1 || projection.Resources[0].Asset.OwnerID != "owner" || projection.Resources[0].Asset.OrganizationID != "original-school" {
		t.Fatal("生成媒体丢失原作者或机构", err)
	}
	found := false
	for _, ref := range projection.References {
		found = found || ref.Scope == AccessUser && ref.SubjectID == "owner" && ref.SourceType == "jobsById"
	}
	if !found {
		t.Fatal("未附到作品的任务图片不能由原作者读取")
	}
	for _, ref := range projection.References {
		if ref.Scope == AccessPublic {
			t.Fatal("未发布的生成结果提前公开")
		}
	}
}

func TestMediaAccessProjectionGrantsCourseMediaToActiveClassTeacher(t *testing.T) {
	const source = "https://media.invalid/api/public/v1/assets/course-media/content"
	body := map[string]any{
		"assets": map[string]any{"course-media": map[string]any{
			"asset": Asset{ID: "course-media", OwnerID: "owner", OrganizationID: "org-a", URL: source, Status: "ready"}, "storageKey": "course-media.png",
		}},
		"users": map[string]any{
			"teacher": map[string]any{"id": "teacher", "organizationId": "org-a", "role": "teacher", "status": "active"},
			"student": map[string]any{"id": "student", "organizationId": "org-a", "role": "student", "status": "active"},
		},
		"orgMembers": map[string]any{
			"teacher-member": map[string]any{"id": "teacher-member", "organizationId": "org-a", "userId": "teacher", "role": "teacher", "status": "active", "classIds": []string{}},
			"student-member": map[string]any{"id": "student-member", "organizationId": "org-a", "userId": "student", "role": "student", "status": "active", "classIds": []string{}},
		},
		"classes": map[string]any{"class-a": map[string]any{
			"id": "class-a", "organizationId": "org-a", "teacherId": "teacher", "courseIds": []string{"course-a"},
		}},
		"courses": map[string]any{"course-a": map[string]any{
			"id": "course-a", "schoolId": "org-a", "status": "published",
			"lessons": []any{map[string]any{"title": "媒体课时", "videoUrl": source}},
		}},
	}
	encode := func() []byte {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	projection, err := BuildAccessProjection(encode())
	if err != nil {
		t.Fatal(err)
	}
	teacherGranted, studentGranted := false, false
	for _, ref := range projection.References {
		if ref.ID != "course-media" || ref.Scope != AccessUser || ref.SourceType != "courses" || ref.SourceID != "course-a" {
			continue
		}
		teacherGranted = teacherGranted || ref.SubjectID == "teacher"
		studentGranted = studentGranted || ref.SubjectID == "student"
	}
	if !teacherGranted || studentGranted {
		t.Fatal("课程媒体没有仅按班级教师关系授予当前教师", teacherGranted, studentGranted)
	}

	body["users"].(map[string]any)["teacher"].(map[string]any)["status"] = "disabled"
	projection, err = BuildAccessProjection(encode())
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range projection.References {
		if ref.ID == "course-media" && ref.Scope == AccessUser && ref.SubjectID == "teacher" && ref.SourceType == "courses" {
			t.Fatal("停用教师仍在课程媒体重算中保留授权")
		}
	}
}
