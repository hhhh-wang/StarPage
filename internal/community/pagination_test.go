package community

import (
	"math"
	"testing"
)

func TestPageBoundsClampBeforeMultiplication(t *testing.T) {
	for _, tc := range []struct{ total, page, size, wantPage, wantStart, wantEnd int }{
		{0, math.MaxInt, 12, 1, 0, 0}, {25, math.MaxInt, 12, 3, 24, 25}, {24, 2, 12, 2, 12, 24}, {5, -2, 12, 1, 0, 5},
	} {
		page, _, start, end := PageBounds(tc.total, tc.page, tc.size)
		if page != tc.wantPage || start != tc.wantStart || end != tc.wantEnd {
			t.Fatalf("错误分页边界：%d %d %d", page, start, end)
		}
	}
}
