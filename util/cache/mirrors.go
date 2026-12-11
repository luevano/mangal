package cache

import (
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
)

// DeleteMirror forgets the mirror that last worked for the provider, so its preferred one is
// tried first again, in the databases st.
func DeleteMirror(st storage.Storage, providerID string) error {
	store, err := StoreOf(st, providerID, string(libmangal.CacheMirrors))
	if err != nil {
		return err
	}
	return store.Delete(providerID)
}
