package print

import (
	"errors"
	"strings"
	"unicode/utf8"
)

func PrepareAddress(input AddressInput) (*Address, error) {
	value := &Address{Recipient: strings.TrimSpace(input.Recipient), Phone: strings.TrimSpace(input.Phone),
		Province: strings.TrimSpace(input.Province), City: strings.TrimSpace(input.City), District: strings.TrimSpace(input.District),
		Detail: strings.TrimSpace(input.Detail), PostalCode: strings.TrimSpace(input.PostalCode), IsDefault: input.IsDefault}
	if value.Recipient == "" || utf8.RuneCountInString(value.Recipient) > 30 {
		return nil, errors.New("收货人姓名需为 1-30 字")
	}
	if len(value.Phone) != 11 || value.Phone[0] != '1' {
		return nil, errors.New("请填写有效的收货手机号")
	}
	for _, char := range value.Phone {
		if char < '0' || char > '9' {
			return nil, errors.New("请填写有效的收货手机号")
		}
	}
	for _, field := range []struct {
		text string
		max  int
	}{{value.Province, 40}, {value.City, 40}, {value.District, 40}, {value.Detail, 160}} {
		if field.text == "" || utf8.RuneCountInString(field.text) > field.max {
			return nil, errors.New("请完整填写省、市、区和详细地址，省市区最多各 40 字，详细地址最多 160 字")
		}
	}
	if utf8.RuneCountInString(value.PostalCode) > 20 {
		return nil, errors.New("邮政编码最多 20 字")
	}
	return value, nil
}

func SameAddressDetails(a, b Address) bool {
	return a.Recipient == b.Recipient && a.Phone == b.Phone && a.Province == b.Province && a.City == b.City &&
		a.District == b.District && a.Detail == b.Detail && a.PostalCode == b.PostalCode
}
