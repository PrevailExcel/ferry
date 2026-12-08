package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestRecategorizeMovesPackagesOutOfOther(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	ctx := client.Context()

	other, err := model.Query[models.Category]().WhereEq("slug", "other").Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	tenancy := client.Create(factories.Package.State(func(_ *factory.Faker, p *models.Package) {
		p.RepoName = "laravel-go-tenancy"
		p.Description = new("Multi-tenancy for Laravel Go")
		p.CategoryID = &other
	}))

	moved, err := actions.Recategorize(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if moved < 1 {
		t.Fatalf("moved = %d", moved)
	}

	slug, err := model.Query[models.Category]().WhereEq("id", *mustReload(t, client, tenancy.ID).CategoryID).Value[string](ctx, "slug")
	if err != nil || slug != "multi-tenancy" {
		t.Fatalf("category = %q, %v", slug, err)
	}

	again, err := actions.Recategorize(ctx)
	if err != nil || again != 0 {
		t.Fatalf("second run moved %d, %v", again, err)
	}
	client.AssertDatabaseHas("categories", db.Values{"slug": "security-and-privacy"})
}

func mustReload(t *testing.T, client *laraveltest.Client, id int64) models.Package {
	t.Helper()
	pkg, err := model.Query[models.Package]().WhereEq("id", id).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return pkg
}