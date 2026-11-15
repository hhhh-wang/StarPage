package timestamp

import "time"

// 新版本使用 PostgreSQL 的微秒精度；旧快照中的精确时间保持原值。
func Next(previous, now time.Time) time.Time {
	value := now.UTC().Truncate(time.Microsecond)
	if !value.After(previous) {
		value = previous.UTC().Truncate(time.Microsecond).Add(time.Microsecond)
	}
	return value
}

// 查询保留原版本的精确时间，同微秒的其他时间也不能冒充原版本。
func Matches(expected, current time.Time) bool {
	return expected.Equal(current)
}
