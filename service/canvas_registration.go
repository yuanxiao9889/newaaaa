package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const CanvasGrantTTL = time.Minute

// The raw ticket is delivered only to the desktop. Only a digest of the
// origin-bound browser cookie ever reaches the cache or the redirect URL.
type CanvasGrant struct {
	UserID      int
	AuthVersion int64
	Expires     int64
}

var localCanvasGrants sync.Map

func CanvasDigest(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

func IssueCanvasGrant(ctx context.Context, userID int, version int64, origin string) string {
	if userID <= 0 || version <= 0 {
		return ""
	}
	var b [32]byte
	rand.Read(b[:])
	ticket := hex.EncodeToString(b[:])
	key := "auth:canvas:" + CanvasDigest(CanvasDigest(origin+":"+ticket))
	grant := CanvasGrant{userID, version, time.Now().Add(CanvasGrantTTL).Unix()}
	if common.RedisEnabled {
		data, err := common.Marshal(grant)
		if err != nil || common.RDB == nil {
			return ""
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if ok, err := common.RDB.SetNX(ctx, key, data, CanvasGrantTTL).Result(); err != nil || !ok {
			return ""
		}
	} else {
		localCanvasGrants.Store(key, grant)
		time.AfterFunc(CanvasGrantTTL, func() { localCanvasGrants.Delete(key) })
	}
	return ticket
}

// GET and DEL must be atomic even across gateway replicas on older Redis.
func TakeCanvasGrant(ctx context.Context, proof string) (CanvasGrant, bool) {
	key := "auth:canvas:" + CanvasDigest(proof)
	var grant CanvasGrant
	if common.RedisEnabled {
		if common.RDB == nil {
			return grant, false
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		raw, err := common.RDB.Eval(ctx, "local v = redis.call('GET',KEYS[1]); redis.call('DEL',KEYS[1]); return v", []string{key}).Text()
		if err != nil || common.UnmarshalJsonStr(raw, &grant) != nil {
			return CanvasGrant{}, false
		}
	} else {
		value, ok := localCanvasGrants.LoadAndDelete(key)
		if !ok {
			return grant, false
		}
		grant = value.(CanvasGrant)
	}
	return grant, grant.Expires > time.Now().Unix() && grant.UserID > 0 && grant.AuthVersion > 0
}
