package catalog

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNormalizeComposerName(t *testing.T) {
	good := map[string]string{
		"spatie/laravel-permission":                         "spatie/laravel-permission",
		"  Spatie/Laravel-Permission ":                      "spatie/laravel-permission",
		"https://packagist.org/packages/laravel/horizon":    "laravel/horizon",
		"unicodeveloper/laravel-paystack":                   "unicodeveloper/laravel-paystack",
		"barryvdh/laravel-dompdf":                           "barryvdh/laravel-dompdf",
		"php-http/guzzle7-adapter":                          "php-http/guzzle7-adapter",
		"symfony/polyfill-php80":                            "symfony/polyfill-php80",
		"laravel/framework":                                 "laravel/framework",
		"packagist.org/packages/spatie/laravel-backup.json": "spatie/laravel-backup",
	}
	for in, want := range good {
		got, ok := NormalizeComposerName(in)
		if !ok || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, ok, want)
		}
	}

	for _, bad := range []string{"", "laravel", "not a package", "a/b/c", "-x/y", "x/y-", "vendor/"} {
		if _, ok := NormalizeComposerName(bad); ok {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestIsOfficialPort(t *testing.T) {
	cases := []struct {
		php, phpOwner, portOwner string
		want                     bool
	}{
		{"spatie/laravel-permission", "spatie", "spatie", true},
		{"spatie/laravel-permission", "", "Spatie", true},
		{"unicodeveloper/laravel-paystack", "unicodeveloper", "prevailexcel", false},
		{"laravel/horizon", "laravel", "someone", false},
		{"lettermint/lettermint-laravel", "lettermint", "lettermint", true},
		{"vendorx/pkg", "different-org", "different-org", true},
		{"spatie/x", "spatie", "", false},
	}
	for _, tc := range cases {
		if got := IsOfficialPort(tc.php, tc.phpOwner, tc.portOwner); got != tc.want {
			t.Errorf("%s by %s (php owner %q): got %v", tc.php, tc.portOwner, tc.phpOwner, got)
		}
	}
}

func TestAssessMaintenance(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ago := func(days int) *time.Time {
		t := now.Add(-time.Duration(days) * 24 * time.Hour)
		return &t
	}

	cases := []struct {
		name     string
		pushed   *time.Time
		released *time.Time
		archived bool
		want     string
	}{
		{"recent push", ago(3), nil, false, Active},
		{"recent release wins", ago(400), ago(10), false, Active},
		{"quiet", ago(200), nil, false, Quiet},
		{"stale", ago(500), ago(600), false, Stale},
		{"archived", ago(1), nil, true, Archived},
		{"no data", nil, nil, false, Unknown},
	}
	for _, tc := range cases {
		if got := AssessMaintenance(now, tc.pushed, tc.released, tc.archived); got.Status != tc.want {
			t.Errorf("%s: got %s", tc.name, got.Status)
		}
	}
}

func TestParseFerryManifest(t *testing.T) {
	m, err := ParseFerryManifest(`{"ports":"Unicodeveloper/Laravel-Paystack","parity":"Partial","missing":["Split payments", "  Bulk   transfers ", ""]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := FerryManifest{Ports: "unicodeveloper/laravel-paystack", Parity: "partial", Missing: []string{"Split payments", "Bulk transfers"}}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %+v", m)
	}

	if m, err := ParseFerryManifest(`{}`); err != nil || m.Ports != "" || m.Parity != "" {
		t.Fatalf("empty manifest: %+v %v", m, err)
	}

	bad := []string{
		`not json`,
		`{"ports":"not a package"}`,
		`{"parity":"mostly"}`,
		`{"parity":"complete","missing":["Webhooks"]}`,
	}
	for _, contents := range bad {
		if _, err := ParseFerryManifest(contents); err == nil {
			t.Errorf("%s should be rejected", contents)
		}
	}

	long := `{"missing":["` + strings.Repeat("x", 500) + `"]}`
	if m, _ := ParseFerryManifest(long); len(m.Missing[0]) != 200 {
		t.Fatalf("long item = %d", len(m.Missing[0]))
	}
}

func TestParseFerryManifestListsSeveralPorts(t *testing.T) {
	m, err := ParseFerryManifest(`{"ports":["spatie/laravel-pdf","Barryvdh/Laravel-Dompdf","https://packagist.org/packages/dompdf/dompdf","barryvdh/laravel-dompdf",""],"parity":"partial"}`)
	if err != nil {
		t.Fatal(err)
	}
	if m.Ports != "spatie/laravel-pdf" {
		t.Fatalf("main = %q, want the first", m.Ports)
	}
	if want := []string{"barryvdh/laravel-dompdf", "dompdf/dompdf"}; !reflect.DeepEqual(m.AlsoPorts, want) {
		t.Fatalf("others = %v, want %v (normalized, without blanks or repeats)", m.AlsoPorts, want)
	}

	// One name, as a string or a list of one, means the same.
	for _, contents := range []string{`{"ports":"laravel/horizon"}`, `{"ports":["laravel/horizon"]}`} {
		if m, err := ParseFerryManifest(contents); err != nil || m.Ports != "laravel/horizon" || m.AlsoPorts != nil {
			t.Fatalf("%s: %+v %v", contents, m, err)
		}
	}
	if m, err := ParseFerryManifest(`{"ports":[]}`); err != nil || m.Ports != "" {
		t.Fatalf("empty list: %+v %v", m, err)
	}

	many := make([]string, 0, MaxPorts+1)
	for i := range MaxPorts + 1 {
		many = append(many, fmt.Sprintf(`"socialiteproviders/provider-%d"`, i))
	}
	bad := []string{
		`{"ports":["spatie/laravel-pdf","not a package"]}`,
		`{"ports":{"main":"spatie/laravel-pdf"}}`,
		`{"ports":42}`,
		`{"ports":[` + strings.Join(many, ",") + `]}`,
	}
	for _, contents := range bad {
		if _, err := ParseFerryManifest(contents); err == nil {
			t.Errorf("%.80s should be rejected", contents)
		}
	}
	if _, err := ParseFerryManifest(`{"ports":[` + strings.Join(many[:MaxPorts], ",") + `]}`); err != nil {
		t.Fatalf("%d ports should be accepted: %v", MaxPorts, err)
	}
}

func TestParityLabel(t *testing.T) {
	if ParityLabel(ParityComplete) != "Feature complete" || ParityLabel("") != "Parity not declared" {
		t.Fatal("labels")
	}
}

func TestPortCandidates(t *testing.T) {
	cases := map[string][]string{
		"spatie/laravel-permission-go":         {"spatie/laravel-permission"},
		"spatie/laravel-permission-rust":       {"spatie/laravel-permission"},
		"jfatr/laravel-tenancy-rs":             {"jfatr/laravel-tenancy"},
		"jeffersongoncalves/laravel-go-ahrefs": {"jeffersongoncalves/laravel-ahrefs"},
		"tighten/ziggy-go":                     {"tighten/ziggy"},
		"Spatie/Laravel-Backup-Go":             {"spatie/laravel-backup"},
		"someone/go-thing":                     {"someone/thing"},
		"PrevailExcel/laravel-go-paystack":     {"prevailexcel/laravel-paystack"},
		"rivervo/laravel-permission":           nil,
		"orhan17/laravel-sanctum-go":           {"orhan17/laravel-sanctum", "laravel/sanctum"},
		"runforyou-ai/laravel-go-sanctum":      {"runforyou-ai/laravel-sanctum", "laravel/sanctum"},
		"rivervo/laravel-sanctum":              {"laravel/sanctum"},
		"someone/laravel-scout-elastic-go":     {"someone/laravel-scout-elastic"},
		"someone/pulse-go":                     {"someone/pulse"},
		"someone/gopher":                       nil,
	}
	for full, want := range cases {
		repo, _ := ParseGitHubURL(full)
		got := PortCandidates(repo)
		if !reflect.DeepEqual(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("%s: got %v, want %v", full, got, want)
		}
	}
}
