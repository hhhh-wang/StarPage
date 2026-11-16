package video

import (
	"reflect"
	"testing"
	"time"
)

func TestVideoCommandPatchKeepsOmittedShotsAndExactSource(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	current := Project{WorkID: "work", OwnerID: "owner", CreatedAt: now, UpdatedAt: now, Shots: []Shot{{ID: "original", Index: 2, Duration: 3.123456789, TransitionDuration: .8, Subtitle: "作者字幕"}}, AgreementVersion: "old-agreement", AgreementAcceptedAt: &now}
	before := current
	before.Shots = append([]Shot(nil), current.Shots...)
	script := " 新脚本 "
	patched, err := PrepareProjectPatch(current, PatchProjectInput{Script: &script}, now, "new-agreement", func(string) string { return "generated" })
	if err != nil || !reflect.DeepEqual(patched.Shots, current.Shots) || !patched.CreatedAt.Equal(now) || !patched.UpdatedAt.After(now) || patched.Script != "新脚本" || !reflect.DeepEqual(current, before) {
		t.Fatal("省略字段没有保留原镜头/协议/时间或修改了原项目", err)
	}
	empty := []Shot{}
	cleared, err := PrepareProjectPatch(patched, PatchProjectInput{Shots: &empty}, now, "new-agreement", func(string) string { return "generated" })
	if err != nil || cleared.Shots == nil || len(cleared.Shots) != 0 || cleared.Duration != 0 {
		t.Fatal("明确空镜头与省略镜头混淆", err)
	}
	declined := false
	if _, err := PrepareProjectPatch(current, PatchProjectInput{Script: &script, AgreementAccepted: &declined}, now, "new-agreement", nil); err == nil || !reflect.DeepEqual(current, before) {
		t.Fatal("无效协议留下部分脚本修改")
	}
}
