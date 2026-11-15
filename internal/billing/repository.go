package billing

import "context"

type Repository interface {
	LoadAccount(context.Context, string) (*Account, error)
	LoadLedger(context.Context, string) ([]LedgerEntry, error)
	LoadAccountLedger(context.Context, string) (*AccountLedger, error)
}

type AccountLedger struct {
	Account Account
	Ledger  []LedgerEntry
}
