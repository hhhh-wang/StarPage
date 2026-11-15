package cards

import "testing"

func TestPatchValidationBeforeMutation(t *testing.T) {
	name, empty, step := "有效名称", " ", 9
	if err := ValidateSetPatch(PatchSetInput{Name: &name, Step: &step}); err == nil {
		t.Fatal("无效步骤未拒绝")
	}
	if err := ValidateCardPatch(PatchCardInput{Name: &empty}); err == nil {
		t.Fatal("空名称未拒绝")
	}
	if err := ValidateCardPatch(PatchCardInput{Name: &name}); err != nil {
		t.Fatal(err)
	}
}
