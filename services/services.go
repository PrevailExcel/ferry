package services

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
)

const userAgent = "Ferry (https://ferrypkg.xyz)"

type Services struct {
	GitHub    *httpclient.Client
	Crates    *httpclient.Client
	GoProxy   *httpclient.Client
	Packagist *httpclient.Client
	// Raw reads repository files from raw.githubusercontent.com, which
	// doesn't count against the GitHub API's hourly limit.
	Raw *httpclient.Client

	// CanSearchGitHub reports whether a token is set: GitHub's code search,
	// which finds Laravel Go packages, refuses anonymous requests...
	CanSearchGitHub bool

	// Indexing is false on a copy of Ferry that search engines should skip,
	// such as a staging subdomain: SEARCH_INDEXING=false.
	Indexing bool

	// IndexNow tells Bing, Yandex and the other IndexNow engines (and the AI
	// search built on Bing) about new pages the moment Ferry lists them. It
	// needs INDEXNOW_KEY, any 32 to 128 letters and digits.
	IndexNow    *httpclient.Client
	IndexNowKey string
}

func New(env *config.Env, app *laravel.App) Services {
	token := env.String("GITHUB_TOKEN", "")

	github := httpclient.BaseURL("https://api.github.com").
		UserAgent(userAgent).
		Header("X-GitHub-Api-Version", "2022-11-28").
		Timeout(20 * time.Second)
	if token != "" {
		github = github.Token(token)
	}

	raw := httpclient.BaseURL("https://raw.githubusercontent.com").UserAgent(userAgent).Timeout(20 * time.Second)
	if token != "" {
		raw = raw.Token(token)
	}

	return Services{
		GitHub:          github,
		Raw:             raw,
		Crates:          httpclient.BaseURL("https://crates.io/api/v1").UserAgent(userAgent).AcceptJSON().Timeout(20 * time.Second),
		GoProxy:         httpclient.BaseURL("https://proxy.golang.org").UserAgent(userAgent).Timeout(20 * time.Second),
		Packagist:       httpclient.BaseURL("https://packagist.org").UserAgent(userAgent).AcceptJSON().Timeout(10 * time.Second),
		CanSearchGitHub: token != "",
		Indexing:        env.Bool("SEARCH_INDEXING", true),
		IndexNow:        httpclient.BaseURL("https://api.indexnow.org").UserAgent(userAgent).Timeout(10 * time.Second),
		IndexNowKey:     env.String("INDEXNOW_KEY", ""),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
