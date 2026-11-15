package video

import (
	"math"
	"testing"
)

func TestVideoPatchValidationRejectsInvalidTimingAndDuplicates(t *testing.T) {
	futureStep, noAgreement, invalidDuration := 9, false, math.NaN()
	for _, input := range []PatchProjectInput{
		{Step: &futureStep}, {AgreementAccepted: &noAgreement}, {Duration: &invalidDuration},
		{Shots: &[]Shot{{ID: "same", Duration: 3}, {ID: "same", Duration: 4}}},
		{Shots: &[]Shot{{ID: "shot", Duration: math.Inf(1)}}},
		{Shots: &[]Shot{{ID: "shot", Duration: 3, TransitionDuration: math.NaN()}}},
	} {
		if err := ValidatePatch(input); err == nil {
			t.Fatal("无效视频参数未拒绝")
		}
	}
	if err := ValidatePatch(PatchProjectInput{Shots: &[]Shot{{Duration: 4}, {Duration: 5}}}); err != nil {
		t.Fatal("允许服务端补齐缺省 ID", err)
	}
}
