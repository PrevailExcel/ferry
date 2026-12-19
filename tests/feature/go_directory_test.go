package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/models"
	"app/support/catalog"
	"app/tests"
)

func TestImportingAModuleInTheGoDirectory(t *testing.T) {
	for _, test := range []struct {
		name, root string
		language   catalog.Language
		module     string
	}{
		{"no root manifest", "", catalog.Go, "github.com/PrevailExcel/laravel-go-paystack/go"},
		{"root Go module wins", "go.mod", catalog.Go, "github.com/PrevailExcel/laravel-go-paystack"},
		{"root Rust crate wins", "Cargo.toml", catalog.Rust, "laravel-rust-paystack"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := tests.New(t)
			client.Seed("categories")
			tree := []map[string]string{{"path": "go/go.mod", "type": "blob"}}
			if test.root != "" {
				tree = append(tree, map[string]string{"path": test.root, "type": "blob"})
			}
			fake := httpclienttest.New(client).
				Respond("api.github.com/repos/prevailexcel/laravel-go-paystack/git/trees/*", httpclienttest.JSON(map[string]any{"tree": tree})).
				Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/go/go.mod",
					httpclienttest.Text("module github.com/PrevailExcel/laravel-go-paystack/go\n\nrequire go.laravel.com v0.2.0\n")).
				Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/Cargo.toml",
					httpclienttest.Text("[package]\nname = \"laravel-rust-paystack\"\n[dependencies]\nlaravel-rust = \"0.2\"\n")).
				Respond("crates.io/api/v1/crates/laravel-rust-paystack", httpclienttest.JSON(map[string]any{
					"crate": map[string]string{"max_stable_version": "0.2.0"},
				}))
			fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")
			fakePackagist(fake)

			pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
			if err != nil {
				t.Fatal(err)
			}
			if pkg.Language != test.language || pkg.Module != test.module {
				t.Fatalf("listed %s %q, want %s %q", pkg.Language, pkg.Module, test.language, test.module)
			}
		})
	}
}
