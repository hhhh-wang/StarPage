package app

import "time"

func contentVersionMatches(expected, current time.Time) bool {
	return expected.Equal(current) || expected.Equal(current.Truncate(time.Microsecond))
}
