package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPhpPackagesTable(ctx context.Context) error {
	return schema.Create(ctx, "php_packages", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Text("description").Nullable()
		table.String("repository").Nullable()
		table.String("repo_owner").Length(100).Nullable()
		table.BigInteger("downloads").Default(0)
		table.BigInteger("favers").Default(0)
		table.Boolean("abandoned").Default(false)
		table.String("replacement").Nullable()
		table.Timestamp("synced_at").Nullable()
		table.Timestamps()
	})
}

func addLineageToPackages(ctx context.Context) error {
	return schema.Alter(ctx, "packages", func(table *schema.Blueprint) {
		table.Boolean("official").Default(false)
		table.String("parity").Length(20).Nullable()
		table.Text("missing_features").Nullable()
		table.Text("manifest_error").Nullable()
		table.Timestamp("pushed_at").Nullable()
		table.BigInteger("open_issues").Default(0)
	})
}
