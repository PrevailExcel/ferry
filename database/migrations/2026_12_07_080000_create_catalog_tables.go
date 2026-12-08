package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("name")
		table.Integer("position").Default(0)
		table.Timestamps()
	})
}

func createPackagesTable(ctx context.Context) error {
	return schema.Create(ctx, "packages", func(table *schema.Blueprint) {
		table.ID()
		table.String("language").Length(10)
		table.String("module")
		table.String("repo_owner").Length(100)
		table.String("repo_name").Length(100)
		table.Text("description").Nullable()
		table.String("homepage").Nullable()
		table.String("license").Length(64).Nullable()
		table.BigInteger("stars").Default(0)
		table.String("latest_version").Length(64).Nullable()
		table.Timestamp("released_at").Nullable()
		table.String("ported_from").Nullable()
		table.ForeignID("category_id").Nullable().References("categories").NullOnDelete()
		table.String("source").Length(20)
		table.String("status").Length(20).Default("listed")
		table.Boolean("archived").Default(false)
		table.Timestamp("synced_at").Nullable()
		table.Timestamps()

		table.Unique("language", "module")
		table.Unique("language", "repo_owner", "repo_name")
		table.Index("status", "language")
		table.Index("ported_from")
	})
}

func createPortRequestsTable(ctx context.Context) error {
	return schema.Create(ctx, "port_requests", func(table *schema.Blueprint) {
		table.ID()
		table.String("php_package").Unique()
		table.BigInteger("votes").Default(1)
		table.Timestamps()
	})
}
