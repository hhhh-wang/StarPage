package billing

import "time"

func AccountView(account Account, now time.Time) Account {
	result := copyAccount(account)
	refreshExpiry(&result, now)
	return result
}
