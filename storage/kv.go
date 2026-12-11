package storage

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/luevano/mangal/v5/log"
	"github.com/philippgille/gokv"
	"github.com/philippgille/gokv/encoding"
	"github.com/philippgille/gokv/util"
)

var _ gokv.Store = KV{}

// KV is a gokv.Store over a kv shaped table (see kvTable), for one owner.
// Values are gob encoded, so types stored as interfaces must be registered with gob.
type KV struct {
	DB    *DB
	Table string
	Owner string
	// TTL of the values set, 0 for no expiry.
	TTL time.Duration
	// Keyring keeps the values set in the OS keyring, the row only says so. Values already
	// there are read either way.
	Keyring bool
	// Secure erases replaced and deleted values from the file (secrets), see inSecureTx.
	Secure bool
}

// inTx runs f in a transaction, a secure one for a Secure store.
func (s KV) inTx(f func(*sql.Tx) error) error {
	if s.Secure {
		return s.DB.inSecureTx(f)
	}
	return s.DB.InTx(f)
}

var codec = encoding.Gob

func (s KV) Set(k string, v any) error {
	if err := util.CheckKeyAndValue(k, v); err != nil {
		return err
	}
	data, err := codec.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s %q: %w", s.Table, k, err)
	}
	var expires int64
	if s.TTL > 0 {
		expires = time.Now().Add(s.TTL).Unix()
	}
	if s.Keyring {
		if err := keyringSet(s.Table, s.Owner, k, data); err != nil {
			return fmt.Errorf("set %s %q: %w", s.Table, k, err)
		}
		data = inKeyring
	}
	err = s.inTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO `+s.Table+` (owner, key, value, expires) VALUES (?, ?, ?, ?)
ON CONFLICT (owner, key) DO UPDATE SET value = excluded.value, expires = excluded.expires`,
			s.Owner, k, data, expires)
		return err
	})
	if err != nil {
		return fmt.Errorf("set %s %q: %w", s.Table, k, err)
	}
	return nil
}

// Update changes the value in one write transaction, so a change another process makes
// meanwhile isn't lost. v (a pointer) gets the stored value, stays as it is without one
// (or an expired one); change then changes it and must not use the database (the
// transaction holds its connection). Not for a Keyring KV.
func (s KV) Update(k string, v any, change func()) error {
	if err := util.CheckKeyAndValue(k, v); err != nil {
		return err
	}
	err := s.inTx(func(tx *sql.Tx) error {
		var data []byte
		var expires int64
		err := tx.QueryRow(`SELECT value, expires FROM `+s.Table+` WHERE owner = ? AND key = ?`, s.Owner, k).Scan(&data, &expires)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && (expires == 0 || expires >= time.Now().Unix()) {
			// another type's value (an older mangal's) is a miss, as in Get
			if codec.Unmarshal(data, v) != nil {
				log.Warn("update %s %q: its value can't be read, replaced", s.Table, k)
			}
		}
		change()
		if data, err = codec.Marshal(v); err != nil {
			return err
		}
		if s.TTL > 0 {
			expires = time.Now().Add(s.TTL).Unix()
		} else {
			expires = 0
		}
		_, err = tx.Exec(`INSERT INTO `+s.Table+` (owner, key, value, expires) VALUES (?, ?, ?, ?)
ON CONFLICT (owner, key) DO UPDATE SET value = excluded.value, expires = excluded.expires`,
			s.Owner, k, data, expires)
		return err
	})
	if err != nil {
		return fmt.Errorf("update %s %q: %w", s.Table, k, err)
	}
	return nil
}

func (s KV) Get(k string, v any) (bool, error) {
	if err := util.CheckKeyAndValue(k, v); err != nil {
		return false, err
	}
	var data []byte
	var expires int64
	err := s.DB.QueryRow(`SELECT value, expires FROM `+s.Table+` WHERE owner = ? AND key = ?`, s.Owner, k).Scan(&data, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get %s %q: %w", s.Table, k, err)
	}
	if expires != 0 && expires < time.Now().Unix() {
		return false, s.Delete(k)
	}
	if bytes.Equal(data, inKeyring) {
		var found bool
		if data, found, err = keyringGet(s.Table, s.Owner, k); err != nil || !found {
			if err != nil {
				return false, fmt.Errorf("get %s %q: %w", s.Table, k, err)
			}
			// removed from the keyring by hand
			return false, s.Delete(k)
		}
	}
	// gob leaves the fields it has no value for (zero values aren't encoded) as they were
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv.Elem().SetZero()
	}
	if err := codec.Unmarshal(data, v); err != nil {
		// e.g. the type changed since it was stored: a miss, the next Set replaces it; told,
		// a login read so looks like a logout
		log.Warn("read %s %s %q: %s (ignored)", s.Table, s.Owner, k, err)
		return false, nil
	}
	return true, nil
}

func (s KV) Delete(k string) error {
	if err := util.CheckKey(k); err != nil {
		return err
	}
	var data []byte
	err := s.DB.QueryRow(`SELECT value FROM `+s.Table+` WHERE owner = ? AND key = ?`, s.Owner, k).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete %s %q: %w", s.Table, k, err)
	}
	if bytes.Equal(data, inKeyring) {
		if err := keyringDelete(s.Table, s.Owner, k); err != nil {
			return fmt.Errorf("delete %s %q: %w", s.Table, k, err)
		}
	}
	if err := s.inTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM `+s.Table+` WHERE owner = ? AND key = ?`, s.Owner, k)
		return err
	}); err != nil {
		return fmt.Errorf("delete %s %q: %w", s.Table, k, err)
	}
	return nil
}

// Close does nothing, the database stays open for the whole process.
func (s KV) Close() error {
	return nil
}
