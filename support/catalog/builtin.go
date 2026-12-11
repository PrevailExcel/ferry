package catalog

// BuiltIn is a PHP package's job done by the framework itself, so an app
// moving to that framework needs no port.
type BuiltIn struct {
	Feature string `json:"feature"`
	Docs    string `json:"docs"`
	Note    string `json:"note,omitempty"`
}

type builtInFeature struct {
	feature  string
	page     string
	goNote   string
	rustNote string
}

// builtIns lists only what the Laravel Go and Laravel Rust docs both cover.
// Where a framework does less than the PHP package, the note says so. Leave
// out anything that replaces just part of a package, such as Reverb, whose
// bundled server is for local development.
var builtIns = map[string]builtInFeature{
	"inertiajs/inertia-laravel": {feature: "Inertia", page: "inertia"},
	"laravel/pennant":           {feature: "Feature flags", page: "feature-flags"},
	"laravel/scout": {
		feature:  "Search",
		page:     "search",
		goNote:   "Ships with database, Meilisearch, Typesense and Turbopuffer engines. Algolia needs an engine of your own.",
		rustNote: "Ships with database, Meilisearch, Typesense and Turbopuffer engines. Algolia isn't included.",
	},
	"laravel/socialite": {
		feature:  "Social login",
		page:     "social-login",
		goNote:   "Ships with Google, GitHub and Microsoft. You register other providers yourself.",
		rustNote: "Ships with Google, GitHub and Microsoft. You register other providers yourself.",
	},
	"guzzlehttp/guzzle": {feature: "HTTP client", page: "http-client"},
	"predis/predis": {
		feature:  "Redis",
		page:     "redis",
		rustNote: "Turn on the redis Cargo feature.",
	},
	"league/flysystem-aws-s3-v3": {
		feature:  "S3 file storage",
		page:     "filesystem",
		rustNote: "Turn on the s3 Cargo feature.",
	},
}

// FindBuiltIn returns the framework feature that replaces a PHP package in
// one language, or nil when the package needs a port.
func FindBuiltIn(phpPackage string, language Language) *BuiltIn {
	f, ok := builtIns[phpPackage]
	if !ok {
		return nil
	}

	switch language {
	case Go:
		return &BuiltIn{Feature: f.feature, Docs: "https://laravel.com/go/docs/" + f.page, Note: f.goNote}
	case Rust:
		return &BuiltIn{Feature: f.feature, Docs: "https://laravel.com/rust/docs/" + f.page, Note: f.rustNote}
	default:
		return nil
	}
}
