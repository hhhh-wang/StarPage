package httpserver

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type strictJSONChild struct {
	Value string `json:"value"`
}

type strictJSONInput struct {
	Name     string                 `json:"name"`
	Child    strictJSONChild        `json:"child"`
	Items    []strictJSONChild      `json:"items"`
	Metadata map[string]interface{} `json:"metadata"`
}

func TestDecodeStrictJSONAcceptsExactNestedAndArrayFields(t *testing.T) {
	body := `{"name":"ok","child":{"value":"nested"},"items":[{"value":"array"}],"metadata":{"value":"map"}}`
	value, err := decodeStrictTestInput(body)
	if err != nil {
		t.Fatalf("严格解码器拒绝了精确字段: %v", err)
	}
	if value.Child.Value != "nested" || len(value.Items) != 1 || value.Items[0].Value != "array" {
		t.Fatalf("严格解码结果不正确: %+v", value)
	}
}

func TestDecodeStrictJSONRejectsCaseVariantsAtEveryLevel(t *testing.T) {
	for name, body := range map[string]string{
		"top-level":         `{"Name":"ok"}`,
		"nested":            `{"child":{"Value":"nested"}}`,
		"array-container":   `{"Items":[]}`,
		"array-element":     `{"items":[{"Value":"array"}]}`,
		"unknown-top-level": `{"name":"ok","unexpected":true}`,
		"unknown-nested":    `{"child":{"unexpected":true}}`,
		"unknown-in-array":  `{"items":[{"unexpected":true}]}`,
		"escaped-variant":   `{"\u004eame":"ok"}`,
	} {
		t.Run(name, func(t *testing.T) {
			assertStrictJSONRejected(t, body)
		})
	}
}

func TestDecodeStrictJSONValidatesNestedMapValues(t *testing.T) {
	request := httptest.NewRequest("POST", "/", strings.NewReader(`{"children":{"first":{"Value":"nested"}}}`))
	response := httptest.NewRecorder()
	_, err := decodeStrictJSON[struct {
		Children map[string]strictJSONChild `json:"children"`
	}](response, request)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 400 {
		t.Fatalf("映射值中的大小写变体没有被拒绝: %v", err)
	}
}

func TestDecodeStrictJSONRejectsDuplicateFieldsAtEveryLevel(t *testing.T) {
	for name, body := range map[string]string{
		"top-level":          `{"name":"first","name":"second"}`,
		"nested":             `{"child":{"value":"first","value":"second"}}`,
		"array-element":      `{"items":[{"value":"first","value":"second"}]}`,
		"map-value":          `{"metadata":{"key":1,"key":2}}`,
		"escaped-equivalent": `{"name":"first","\u006eame":"second"}`,
	} {
		t.Run(name, func(t *testing.T) {
			assertStrictJSONRejected(t, body)
		})
	}
}

func TestDecodeStrictJSONRejectsTrailingContent(t *testing.T) {
	assertStrictJSONRejected(t, `{"name":"ok"} {"name":"extra"}`)
}

func decodeStrictTestInput(body string) (strictJSONInput, error) {
	request := httptest.NewRequest("POST", "/", strings.NewReader(body))
	response := httptest.NewRecorder()
	return decodeStrictJSON[strictJSONInput](response, request)
}

func assertStrictJSONRejected(t *testing.T, body string) {
	t.Helper()
	_, err := decodeStrictTestInput(body)
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 400 {
		t.Fatalf("%s 没有被严格解码器拒绝: %v", body, err)
	}
}
