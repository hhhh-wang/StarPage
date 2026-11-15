package community

// PageBounds clamps before multiplication so even oversized request pages cannot overflow.
func PageBounds(total, page, pageSize int) (int, int, int, int) {
	if pageSize <= 0 || pageSize > 60 {
		pageSize = 12
	}
	if page < 1 {
		page = 1
	}
	last := 1
	if total > 0 {
		last = (total-1)/pageSize + 1
	}
	if page > last {
		page = last
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	return page, pageSize, start, end
}
