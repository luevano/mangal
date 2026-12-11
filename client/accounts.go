package client

import (
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
)

// AccountsTTL is how long a provider's account is cached: plans and payment dates rarely change.
const AccountsTTL = 12 * time.Hour

// CheckedAccount is a provider's account as it was fetched, cached (by provider id).
type CheckedAccount struct {
	Account libmangal.Account
	Checked time.Time
}

// CachedAccount is the provider's account as core's accounts last fetched it, without a request:
// ok is false when it wasn't fetched in the last accountsTTL.
func CachedAccount(provider string) (_ libmangal.Account, checked time.Time, ok bool, _ error) {
	accounts, err := accountsStore()
	if err != nil {
		return libmangal.Account{}, time.Time{}, false, err
	}
	var cached CheckedAccount
	found, err := accounts.Get(provider, &cached)
	if err != nil || !found {
		return libmangal.Account{}, time.Time{}, false, err
	}
	return cached.Account, cached.Checked, true, nil
}

func accountsStore() (storage.KV, error) {
	st, err := Stores()
	return st.AccountsStore(AccountsTTL), err
}
