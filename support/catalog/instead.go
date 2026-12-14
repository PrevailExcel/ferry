package catalog

// Instead is a listed Go or Rust package that does a PHP package's job
// another way, for PHP packages where a direct port isn't the best route.
// Ferry shows it as "Use instead" in a language with no port, and as "Also
// consider" beside the ports in a language that has some.
type Instead struct {
	// Repository is the listed package, as owner/name on GitHub.
	Repository string
	Reason     string
}

type insteadEntry struct {
	goRepo, rustRepo string
	reason           string
}

// dompdfReason is shared by the wrapper and the engine underneath it.
const dompdfReason = "dompdf's PDF engine is written in PHP, so there's nothing to port. Spatie's laravel-pdf does the same job, turning HTML into PDFs, in Laravel Go and Laravel Rust."

// instead lists PHP packages better replaced than ported. Add one only when
// a direct port makes little sense, such as a wrapper around an engine
// written in PHP, and the package named is listed on Ferry. Keep the reason
// to one or two sentences: it's shown as written on pages, in the API and
// to agents.
var instead = map[string]insteadEntry{
	"barryvdh/laravel-dompdf": {goRepo: "spatie/laravel-pdf-go", rustRepo: "spatie/laravel-pdf-rust", reason: dompdfReason},
	"dompdf/dompdf":           {goRepo: "spatie/laravel-pdf-go", rustRepo: "spatie/laravel-pdf-rust", reason: dompdfReason},
}

// FindInstead returns what Ferry recommends instead of porting a PHP package
// in one language, or nil.
func FindInstead(phpPackage string, language Language) *Instead {
	e, ok := instead[phpPackage]
	if !ok {
		return nil
	}

	repo := e.goRepo
	if language == Rust {
		repo = e.rustRepo
	}
	if repo == "" {
		return nil
	}

	return &Instead{Repository: repo, Reason: e.reason}
}
