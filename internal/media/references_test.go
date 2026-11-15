package media

import "testing"

func TestReferencesURLNestedValuesAndVariants(t *testing.T) {
	const target = "https://assets.example.invalid/api/public/v1/assets/test/content"
	cases := []struct {
		name  string
		value any
		want  bool
	}{
		{"nested-map", map[string]any{"parameters": map[string]any{"references": []any{target}}}, true},
		{"typed-slice", []string{target}, true},
		{"query", target + "?download=1#preview", true},
		{"relative", "/api/public/v1/assets/test/content?format=webp", true},
		{"other-host", "https://other.example.invalid/api/public/v1/assets/test/content", false},
		{"protocol-relative-host", "//other.example.invalid/api/public/v1/assets/test/content", false},
		{"prefix-is-not-reference", target + "-other", false},
		{"prose", "文字提到 " + target, false},
		{"empty", nil, false},
		{"unreadable-blocks-delete", make(chan int), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReferencesURL(tc.value, target); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
