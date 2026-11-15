package community

import "testing"

func TestResolveReadingPageUsesIDAndClampsFallback(t *testing.T) {
	ids := []string{"first", "second"}
	for _, tc := range []struct {
		id          string
		index, want int
	}{{"second", 0, 1}, {"", -20, 0}, {"", 900, 1}, {" first ", 1, 0}} {
		id, index, err := ResolveReadingPage(ids, tc.id, tc.index)
		if err != nil || index != tc.want || id != ids[tc.want] {
			t.Fatalf("页码解析错误：%s %d %v", id, index, err)
		}
	}
	if _, _, err := ResolveReadingPage(ids, "foreign", 0); err == nil {
		t.Fatal("未知页面未拒绝")
	}
	if _, _, err := ResolveReadingPage(nil, "", 0); err == nil {
		t.Fatal("空作品未拒绝")
	}
}

func TestReportEvidenceRejectsExcessInsteadOfDropping(t *testing.T) {
	result, err := ReportEvidence([]string{" first ", "first", "", "second"})
	if err != nil || len(result) != 2 || result[0] != "first" {
		t.Fatal("证据规范化错误")
	}
	if _, err := ReportEvidence([]string{"one", "two", "three", "four"}); err == nil {
		t.Fatal("超过三张证据被静默截断")
	}
}
