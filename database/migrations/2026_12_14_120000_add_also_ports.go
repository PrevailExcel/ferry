package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAlsoPortsTable stores the PHP packages a port's ferry.json lists
// after its main one in "ports". The main one stays in packages.ported_from.
// Official is worked out for each, since a port can be official for one PHP
// package and a community port of another.
func createAlsoPortsTable(ctx context.Context) error {
	return schema.Create(ctx, "also_ports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("package_id").Constrained().CascadeOnDelete()
		table.String("php_package")
		table.Boolean("official").Default(false)
		table.Timestamps()

		table.Unique("package_id", "php_package")
		table.Index("php_package")
	})
}
