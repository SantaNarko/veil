package main

import (
	"sort"
	"strings"
	"testing"
)

func TestParseList(t *testing.T) {
	in := `# StevenBlack style
127.0.0.1 localhost
0.0.0.0 ads.example.com
0.0.0.0 tracker.example.net # comment
! adblock style
||doubleclick.net^
||bad.example.org^$third-party
@@||good.example.com^
*.wild.example
plain.example.io
not a domain line here
`
	var got []string
	parseList(strings.NewReader(in), func(d string) { got = append(got, d) })
	sort.Strings(got)
	want := []string{"ads.example.com", "doubleclick.net", "plain.example.io", "tracker.example.net", "wild.example"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestBlockedSubdomains(t *testing.T) {
	d := &DNSProxy{}
	d.SetBlocklist([]string{"ads.example.com"})
	for name, want := range map[string]bool{"ads.example.com.": true, "x.ads.example.com": true, "example.com": false, "notads.example.com": false} {
		if d.isBlocked(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestCleanDomain(t *testing.T) {
	for in, want := range map[string]string{"https://Tracker.Test/x?y": "tracker.test", "*.ads.io": "ads.io", "nodot": "", " spaced.com ": "spaced.com"} {
		if got := cleanDomain(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
