package portrequests

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type NewPortRequest struct {
	PhpPackage string `json:"php_package" transform:"lowercase"`
}

func (f *NewPortRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PhpPackage, rule.Required, rule.Max(200), rule.Message(
			rule.Regex(`^[a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*$`),
			"Enter the PHP package's Composer name, such as spatie/laravel-backup.",
		)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewPortRequest]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.RequestPort(r, form.PhpPackage); err != nil {
		return web.Fail(err)
	}

	return web.Back().
		WithFragment("request-a-port").
		With("status", "Request noted for "+form.PhpPackage+". Developers browsing Ferry will see it's wanted.")
}
