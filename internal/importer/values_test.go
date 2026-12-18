package importer

import (
	"reflect"
	"testing"
)

func TestParseDate(t *testing.T) {
	cases := []struct {
		in, date, prec string
		bad            bool
	}{
		{"1999-05-29", "1999-05-29", "day", false},
		{"2006-09", "2006-09-01", "month", false},
		{"1992", "1992-01-01", "year", false},
		{"2019-5-29", "", "", true},
		{"2023-02-30", "", "", true},
		{"29/05/1999", "", "", true},
		{"", "", "", true},
	}
	for _, c := range cases {
		d, p, err := parseDate(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("parseDate(%q): want an error, got %s/%s", c.in, d, p)
			}
			continue
		}
		if err != nil || d != c.date || p != c.prec {
			t.Errorf("parseDate(%q) = %s, %s, %v; want %s, %s", c.in, d, p, err, c.date, c.prec)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"Femi Hamzat":               "femi hamzat",
		"  Abdul-Azeez   Adediran ": "abdul azeez adediran",
		"Ọlájídé Adédìrán":          "olajide adediran",
		"Sanwo-Olu, Babajide":       "sanwo olu babajide",
		"Jandor":                    "jandor",
		"":                          "",
	}
	for in, want := range cases {
		if got := normalizeName(in); got != want {
			t.Errorf("normalizeName(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" a;b ; ;a;c ")
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("splitList = %v; want %v", got, want)
	}
	if got := splitList(""); len(got) != 0 {
		t.Errorf("splitList(\"\") = %v; want empty", got)
	}
}

// Blank and "unknown" mean different things for a start and for an end.
func TestKnownAndEndDate(t *testing.T) {
	rc := func(v string) *rowCtx { return &rowCtx{vals: map[string]string{"d": v}} }

	for _, v := range []string{"", "unknown"} {
		if d, p := rc(v).knownDate("d"); d != nil || p != "unknown" {
			t.Errorf("knownDate(%q) = %v, %v; want nil, unknown", v, d, p)
		}
	}
	if d, p := rc("").endDate("d"); d != nil || p != nil {
		t.Errorf("endDate(blank) = %v, %v; want nil, nil (still going)", d, p)
	}
	if d, p := rc("unknown").endDate("d"); d != nil || p != "unknown" {
		t.Errorf("endDate(unknown) = %v, %v; want nil, unknown (ended, date lost)", d, p)
	}
	if d, p := rc("2013").endDate("d"); d != "2013-01-01" || p != "year" {
		t.Errorf("endDate(2013) = %v, %v", d, p)
	}
	bad := rc("13/2013")
	bad.endDate("d")
	if bad.err == nil {
		t.Error("endDate(bad) should record an error")
	}
}
