package signin

import (
	"testing"
	"time"
)

func TestVerifyTOTPMatchesRFC6238(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	cases := map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"}
	for at, code := range cases {
		if !verifyTOTP(secret, code, time.Unix(at, 0)) {
			t.Errorf("code %s at %d rejected", code, at)
		}
	}
	if verifyTOTP(secret, "000000", time.Unix(59, 0)) {
		t.Error("wrong code accepted")
	}
	if !verifyTOTP(secret, "287082", time.Unix(59+30, 0)) {
		t.Error("previous window should be accepted")
	}
	if verifyTOTP(secret, "287082", time.Unix(59+90, 0)) {
		t.Error("code outside the window accepted")
	}
}
