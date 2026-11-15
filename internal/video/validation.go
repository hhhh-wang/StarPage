package video

import (
	"fmt"
	"math"
	"strings"
)

// ValidatePatch 在应用任何字段前检查整次请求，不能因后面的字段无效而留下部分修改。
func ValidatePatch(input PatchProjectInput) error {
	if input.Step != nil && (*input.Step < StepStory || *input.Step > StepPreview) {
		return fmt.Errorf("视频创作步骤必须在 1-4 之间")
	}
	if input.AgreementAccepted != nil && !*input.AgreementAccepted {
		return fmt.Errorf("视频服务协议必须同意后才能继续")
	}
	if input.Duration != nil && !finite(*input.Duration) {
		return fmt.Errorf("视频时长必须为有限数字")
	}
	if input.Shots != nil {
		seen := map[string]bool{}
		for index, shot := range *input.Shots {
			id := strings.TrimSpace(shot.ID)
			if id != "" && seen[id] {
				return fmt.Errorf("第 %d 个镜头标识重复", index+1)
			}
			seen[id] = true
			if !finite(shot.Duration) || !finite(shot.TransitionDuration) {
				return fmt.Errorf("第 %d 个镜头时长必须为有限数字", index+1)
			}
		}
	}
	return nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
