package cache

import "github.com/luevano/libmangal"

// DeleteMirror forgets the mirror that last worked for the provider, so its preferred one is
// tried first again.
func DeleteMirror(providerID string) error {
	store, err := CacheStore(providerID, string(libmangal.CacheMirrors))
	if err != nil {
		return err
	}
	return store.Delete(providerID)
}
