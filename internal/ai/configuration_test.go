package ai

import (
	"reflect"
	"testing"
)

func TestPrepareModelRejectsWholeInvalidPatch(t *testing.T) {
	current := ModelInfo{ID: "test", Name: "原名", Weight: 10, Enabled: true, Capabilities: []string{CapImage}}
	name := "新名字"
	badWeight := -1
	got, err := PrepareModel(current, ModelPatch{Name: &name, Weight: &badWeight})
	if err == nil || !reflect.DeepEqual(got, current) {
		t.Fatal("失败修改未保留原模型")
	}
	caps := []string{CapImage, CapImage, CapText}
	got, err = PrepareModel(current, ModelPatch{Name: &name, Capabilities: &caps})
	if err != nil || len(got.Capabilities) != 2 || current.Name != "原名" {
		t.Fatal("模型规范化错误")
	}
	got.Capabilities[0] = CapVideo
	if current.Capabilities[0] != CapImage {
		t.Fatal("能力切片共享")
	}
	caps = []string{"unknown"}
	if _, err = PrepareModel(current, ModelPatch{Capabilities: &caps}); err == nil {
		t.Fatal("未知能力未拒绝")
	}
}
