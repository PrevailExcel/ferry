package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addKindToPackages(ctx context.Context) error {
	return schema.Alter(ctx, "packages", func(table *schema.Blueprint) {
		table.String("kind").Length(20).Default("package")
		table.Index("kind")
	})
}

func createSkillsTable(ctx context.Context) error {
	return schema.Create(ctx, "skills", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("package_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("description").Nullable()
		table.String("path").Length(500)
		table.Timestamps()

		table.Unique("package_id", "path")
	})
}
