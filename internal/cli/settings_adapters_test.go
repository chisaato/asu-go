package cli

import "testing"

func TestMirrorCacheRuleList(t *testing.T) {
	rules := mirrorCacheRuleList("http://asu-go:8965")
	if len(rules) != 4 {
		t.Fatalf("rules = %d, want 4", len(rules))
	}
	want := []struct{ from, to string }{
		{"https://downloads.openwrt.org/", "http://asu-go:8965/mirror/downloads.openwrt.org/"},
		{"http://downloads.openwrt.org/", "http://asu-go:8965/mirror/downloads.openwrt.org/"},
		{"https://downloads.immortalwrt.org/", "http://asu-go:8965/mirror/downloads.immortalwrt.org/"},
		{"http://downloads.immortalwrt.org/", "http://asu-go:8965/mirror/downloads.immortalwrt.org/"},
	}
	for i, w := range want {
		if rules[i].From != w.from || rules[i].To != w.to {
			t.Errorf("rule %d = %s -> %s, want %s -> %s", i, rules[i].From, rules[i].To, w.from, w.to)
		}
	}
}
