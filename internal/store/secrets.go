package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/jackc/pgx/v5"
)

type Keys struct {
	Signing []byte
	box     cipher.AEAD
}

var invalid = errors.New("invalid stored credential")

func (k *Keys) Seal(value string) ([]byte, error) {
	return k.box.Seal([]byte{1}, nil, []byte(value), []byte("instances.api_key.v1")), nil
}
func (k *Keys) Unseal(data []byte) (string, error) {
	if len(data) < 1+k.box.Overhead() || data[0] != 1 {
		return "", invalid
	}
	v, e := k.box.Open(nil, nil, data[1:], []byte("instances.api_key.v1"))
	if e != nil {
		return "", invalid
	}
	return string(v), nil
}
func keys(a, b []byte) (Keys, error) {
	if len(a) != 32 || len(b) != 32 {
		return Keys{}, invalid
	}
	block, e := aes.NewCipher(a)
	if e != nil {
		return Keys{}, e
	}
	box, e := cipher.NewGCMWithRandomNonce(block)
	return Keys{b, box}, e
}
func (d *DB) initKeys(ctx context.Context, tx pgx.Tx, secret string) error {
	rows, e := tx.Query(ctx, "select key,value from app_settings")
	if e != nil {
		return e
	}
	settings := map[string]string{}
	for rows.Next() {
		var k, v string
		if e = rows.Scan(&k, &v); e != nil {
			return e
		}
		settings[k] = v
	}
	if e = rows.Err(); e != nil {
		return e
	}
	put := func(k, v string) error {
		_, e := tx.Exec(ctx, "insert into app_settings values($1,$2) on conflict(key) do update set value=excluded.value", k, v)
		return e
	}
	source := settings["key_source"]
	if source == "" {
		var n int
		if e = tx.QueryRow(ctx, "select count(*) from instances").Scan(&n); e != nil || n != 0 || len(settings) != 0 {
			return invalid
		}
		if e = put("token_version", "1"); e != nil {
			return e
		}
	} else if settings["token_version"] == "" {
		return invalid
	}
	enc := base64.StdEncoding
	var old Keys
	if source == "database" {
		a, _ := enc.DecodeString(settings["encryption"])
		b, _ := enc.DecodeString(settings["signing"])
		old, e = keys(a, b)
		if e != nil {
			return e
		}
	} else if source != "" && source != "external" {
		return invalid
	}
	if secret == "" {
		if source == "external" {
			return invalid
		}
		if source == "database" {
			d.Keys = old
			return nil
		}
		a, b := make([]byte, 32), make([]byte, 32)
		rand.Read(a)
		rand.Read(b)
		for k, v := range map[string]string{"key_source": "database", "encryption": enc.EncodeToString(a), "signing": enc.EncodeToString(b)} {
			if e = put(k, v); e != nil {
				return e
			}
		}
		d.Keys, e = keys(a, b)
		return e
	}
	derive := func(label string) []byte {
		b, _ := hkdf.Key(sha256.New, []byte(secret), nil, "searcharr/v1/"+label, 32)
		return b
	}
	check := enc.EncodeToString(derive("verifier"))
	if source == "external" && !hmac.Equal([]byte(check), []byte(settings["key_check"])) {
		return invalid
	}
	d.Keys, e = keys(derive("encryption"), derive("signing"))
	if e != nil {
		return e
	}
	if source == "external" {
		return nil
	}
	if source == "database" {
		rows, e = tx.Query(ctx, "select id,api_key from instances for update")
		if e != nil {
			return e
		}
		updates := map[int64][]byte{}
		for rows.Next() {
			var id int64
			var data []byte
			if e = rows.Scan(&id, &data); e != nil {
				return e
			}
			clear, err := old.Unseal(data)
			if err != nil {
				return err
			}
			updates[id], _ = d.Seal(clear)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		for id, data := range updates {
			if _, e = tx.Exec(ctx, "update instances set api_key=$1 where id=$2", data, id); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, "delete from app_settings where key in ('encryption','signing'); update app_settings set value=(value::bigint+1)::text where key='token_version'"); e != nil {
			return e
		}
	}
	if e = put("key_check", check); e != nil {
		return e
	}
	return put("key_source", "external")
}
