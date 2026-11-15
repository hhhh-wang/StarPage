package timestamp

import (
	"testing"
	"time"
)

func TestLegacyVersionReadPrecisionAndMonotonicWrites(t *testing.T) {
	legacy := time.Date(2026, 1, 1, 0, 0, 0, 123456789, time.UTC)
	stored := legacy.Truncate(time.Microsecond)
	if !Matches(legacy, legacy) || Matches(stored, legacy) || Matches(stored.Add(time.Nanosecond), legacy) {
		t.Fatal("旧版本查询值未识别或同微秒的不同旧版本被接受")
	}
	for _, now := range []time.Time{legacy, legacy.Add(-time.Hour), legacy.Add(100 * time.Nanosecond), legacy.Add(time.Hour)} {
		next := Next(legacy, now)
		if !next.After(legacy) || !next.Equal(next.Truncate(time.Microsecond)) || Matches(stored, next) || Matches(legacy, next) {
			t.Fatal("新版本没有在存储精度上推进或接受旧版本")
		}
		if repeated := Next(next, now); !repeated.After(next) {
			t.Fatal("重复或回退时钟没有推进下一版本")
		}
	}
}
