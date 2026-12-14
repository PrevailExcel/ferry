package catalog

import (
	"strings"
	"testing"
)

func TestFindInstead(t *testing.T) {
	goPick := FindInstead("barryvdh/laravel-dompdf", Go)
	rustPick := FindInstead("barryvdh/laravel-dompdf", Rust)
	if goPick == nil || goPick.Repository != "spatie/laravel-pdf-go" {
		t.Fatalf("go = %+v", goPick)
	}
	if rustPick == nil || rustPick.Repository != "spatie/laravel-pdf-rust" {
		t.Fatalf("rust = %+v", rustPick)
	}
	if FindInstead("spatie/laravel-permission", Go) != nil {
		t.Fatal("a package with no entry has nothing instead")
	}

	for php, e := range instead {
		if _, ok := NormalizeComposerName(php); !ok {
			t.Errorf("%q isn't a Composer name", php)
		}
		for _, repo := range []string{e.goRepo, e.rustRepo} {
			if repo != "" && strings.Count(repo, "/") != 1 {
				t.Errorf("%s: %q should be owner/name", php, repo)
			}
		}
		if e.reason == "" {
			t.Errorf("%s needs a reason", php)
		}
	}
}
