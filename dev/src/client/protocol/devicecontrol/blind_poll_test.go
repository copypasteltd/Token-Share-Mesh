package devicecontrol

import "testing"

func TestBlindPollKeyBindsCapabilityAndCanonicalMonotonicCounter(t *testing.T) {
	key, err := BlindPollKey("capability_original", 17)
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := BlindPollSequence("capability_original", key); !ok || n != 17 {
		t.Fatal("original counter not recovered")
	}
	if _, ok := BlindPollSequence("other_capability", key); ok {
		t.Fatal("poll moved to another capability")
	}
}
func TestBlindPollCounterRejectsZeroOverflowAndNoncanonicalReplays(t *testing.T) {
	for _, n := range []uint64{0, 9223372036854775808} {
		if _, err := BlindPollKey("capability_original", n); err == nil {
			t.Fatal("unbounded poll key")
		}
	}
	key, _ := BlindPollKey("capability_original", 1)
	for _, bad := range []string{key + "0_", key[:len(key)-1] + "01", "../" + key} {
		if _, ok := BlindPollSequence("capability_original", bad); ok {
			t.Fatal("noncanonical poll accepted")
		}
	}
}
