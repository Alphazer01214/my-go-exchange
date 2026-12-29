package exchange_api

import "testing"

func TestLimitOrderInputBoundaries(t *testing.T) {
	for _, tc := range []struct {
		clientID int64
		amount   string
		valid    bool
	}{
		{9007199254740991, "99999999999999999999.999999999999999999", true},
		{9007199254740992, "1", false},
		{1, "100000000000000000000", false},
		{1, "0.000000000000000001", true},
		{1, "0.0000000000000000001", false},
	} {
		_, _, err := parseLimit(1, tc.clientID, "limit", "buy", "1", tc.amount)
		if (err == nil) != tc.valid {
			t.Errorf("client_id=%d amount=%s valid=%v, got error %v", tc.clientID, tc.amount, tc.valid, err)
		}
	}
}
