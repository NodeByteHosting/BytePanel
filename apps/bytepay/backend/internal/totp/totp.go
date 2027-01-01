package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

func Verify(secret, code string, now time.Time) bool {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return false
	}
	match := false
	for i := int64(-1); i <= 1; i++ {
		counter := uint64(now.Unix()/30 + i)
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], counter)
		mac := hmac.New(sha1.New, key)
		mac.Write(buf[:])
		sum := mac.Sum(nil)
		offset := sum[len(sum)-1] & 0x0f
		value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
		if hmac.Equal([]byte(fmt.Sprintf("%06d", value%1000000)), []byte(code)) {
			match = true
		}
	}
	return match
}
