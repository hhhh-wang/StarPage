package editor

import (
	"testing"
	"time"
)

func TestPublicationOrderRetainsOriginalTimeBeforeStableIdentifier(t *testing.T) {
	at := time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.UTC)
	later := at.Add(time.Nanosecond)
	first := Publication{ID: "a-earlier", Revision: 3, PublishedAt: &at}
	second := Publication{ID: "z-later", Revision: 3, PublishedAt: &later}
	if !NewerPublication(second, first) || NewerPublication(first, second) {
		t.Fatal("同微秒发布时间被标识顺序替代")
	}
	second.PublishedAt, second.CreatedAt = nil, later
	if !NewerPublication(second, first) {
		t.Fatal("原未知发布时间没有使用记录创建时间")
	}
	second.Revision = 2
	if NewerPublication(second, first) {
		t.Fatal("较低内容版本抢占了较新版本")
	}
}
