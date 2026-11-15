package cards

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func ValidateSetPatch(input PatchSetInput) error {
	if input.Name != nil {
		if name := strings.TrimSpace(*input.Name); name == "" || utf8.RuneCountInString(name) > 40 {
			return fmt.Errorf("套组名称需在 1-40 个字符之间")
		}
	}
	if input.Step != nil && (*input.Step < StepTheme || *input.Step > StepCard) {
		return fmt.Errorf("卡牌步骤必须在 1-3 之间")
	}
	return nil
}

func ValidateCardPatch(input PatchCardInput) error {
	if input.Name != nil {
		if name := strings.TrimSpace(*input.Name); name == "" || utf8.RuneCountInString(name) > 20 {
			return fmt.Errorf("卡牌名称需在 1-20 个字符之间")
		}
	}
	return nil
}
