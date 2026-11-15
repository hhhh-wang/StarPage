package editor

// 同内容版本再次发布时仍按原发布时间排序；标识只用于完全同刻的稳定顺序。
func NewerPublication(a, b Publication) bool {
	if a.Revision != b.Revision {
		return a.Revision > b.Revision
	}
	at, bt := a.CreatedAt, b.CreatedAt
	if a.PublishedAt != nil {
		at = *a.PublishedAt
	}
	if b.PublishedAt != nil {
		bt = *b.PublishedAt
	}
	return at.After(bt) || at.Equal(bt) && a.ID < b.ID
}
