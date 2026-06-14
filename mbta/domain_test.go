package mbta

import (
	"testing"
)

// These tests exercise the URI driver's pure string functions — no network.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "mbta" {
		t.Errorf("Scheme = %q, want mbta", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "mbta" {
		t.Errorf("Identity.Binary = %q, want mbta", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("Red")
	if err != nil {
		t.Fatalf("Classify error: %v", err)
	}
	if typ != "route" {
		t.Errorf("Classify type = %q, want route", typ)
	}
	if id != "Red" {
		t.Errorf("Classify id = %q, want Red", id)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("route", "Red")
	want := "https://api-v3.mbta.com/routes/Red"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("bogus", "x")
	if err == nil {
		t.Error("Locate with unknown type should return error")
	}
}

func TestRouteTypeName(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{0, "Light Rail"},
		{1, "Subway"},
		{2, "Commuter Rail"},
		{3, "Bus"},
		{4, "Ferry"},
		{99, "99"},
	}
	for _, tc := range cases {
		got := routeTypeName(tc.in)
		if got != tc.want {
			t.Errorf("routeTypeName(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
