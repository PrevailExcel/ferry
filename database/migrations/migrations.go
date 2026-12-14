package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_07_080000_create_categories_table", Run: createCategoriesTable},
	{Name: "2026_12_07_080001_create_packages_table", Run: createPackagesTable},
	{Name: "2026_12_07_080002_create_port_requests_table", Run: createPortRequestsTable},
	{Name: "2026_12_07_120000_add_kind_to_packages", Run: addKindToPackages},
	{Name: "2026_12_07_120001_create_skills_table", Run: createSkillsTable},
	{Name: "2026_12_07_140000_create_php_packages_table", Run: createPhpPackagesTable},
	{Name: "2026_12_07_140001_add_lineage_to_packages", Run: addLineageToPackages},
	{Name: "2026_12_14_120000_create_also_ports_table", Run: createAlsoPortsTable},
}
