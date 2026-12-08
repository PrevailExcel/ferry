package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/catalog"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
	{Name: "categories", Run: categories, WithoutEvents: true},
}

func database(ctx context.Context) error {
	return categories(ctx)
}

// categories is safe to run on every deploy: it adds new categories and
// renames existing ones without touching their packages.
func categories(ctx context.Context) error {
	all := append(append([]catalog.Category{}, catalog.Categories...), catalog.Other)

	for position, category := range all {
		_, _, err := model.UpdateOrCreate[models.Category](ctx,
			db.Values{"slug": category.Slug},
			db.Values{"name": category.Name, "position": position},
		)
		if err != nil {
			return err
		}
	}

	return nil
}
