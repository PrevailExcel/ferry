package catalog

import (
	"strings"
	"testing"
)

func TestFindBuiltIn(t *testing.T) {
	inertia := FindBuiltIn("inertiajs/inertia-laravel", Go)
	if inertia == nil || inertia.Docs != "https://laravel.com/go/docs/inertia" {
		t.Fatalf("inertia in Go = %+v", inertia)
	}
	if redis := FindBuiltIn("predis/predis", Rust); redis == nil || !strings.Contains(redis.Note, "Cargo feature") {
		t.Fatalf("redis in Rust = %+v", redis)
	}
	if FindBuiltIn("laravel/sanctum", Go) != nil {
		t.Fatal("neither framework issues API tokens, so Sanctum needs a port")
	}
	if FindBuiltIn("inertiajs/inertia-laravel", "php") != nil {
		t.Fatal("only Go and Rust have built-in features")
	}
}

func TestBuiltInNamesAreNormalized(t *testing.T) {
	for name := range builtIns {
		if got, ok := NormalizeComposerName(name); !ok || got != name {
			t.Errorf("%q isn't a normalized Composer name", name)
		}
	}
}
