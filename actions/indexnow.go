package actions

import (
	"context"
	"fmt"
	"net/url"

	"go.laravel.com/config"

	"app/services"
)

// PingIndexNow tells IndexNow engines (Bing, Yandex, Seznam, Naver, and the
// AI answers built on Bing's index) that pages changed, so they're crawled
// within minutes instead of days. It does nothing without INDEXNOW_KEY or
// when indexing is off.
func PingIndexNow(ctx context.Context, paths []string) error {
	svc := services.From(ctx)
	if svc.IndexNowKey == "" || !svc.Indexing || len(paths) == 0 {
		return nil
	}

	base := config.From(ctx).App.URL
	site, err := url.Parse(base)
	if err != nil || site.Host == "" {
		return fmt.Errorf("IndexNow needs APP_URL to be a full URL, not %q", base)
	}

	urls := make([]string, 0, len(paths))
	for _, p := range paths {
		urls = append(urls, base+p)
	}

	res, err := svc.IndexNow.JSON(map[string]any{
		"host":        site.Host,
		"key":         svc.IndexNowKey,
		"keyLocation": base + "/indexnow.txt",
		"urlList":     urls,
	}).Post(ctx, "/indexnow")
	if err != nil {
		return err
	}
	// 200 and 202 both mean accepted.
	if res.Status != 200 && res.Status != 202 {
		return fmt.Errorf("IndexNow answered %d: %s", res.Status, res.Text())
	}

	return nil
}
