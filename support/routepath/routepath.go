// Package routepath generates browser-relative paths for named routes.
package routepath

import (
	"context"
	neturl "net/url"

	"go.laravel.com/urls"
)

// Path generates a named route through the application router and keeps only
// the browser-relative path/query/fragment used by zatudan's classic SSR wire.
func Path(ctx context.Context, name string, params ...any) (string, error) {
	generated, err := urls.Route(ctx, name, params...)
	if err != nil {
		return "", err
	}
	parsed, err := neturl.Parse(generated)
	if err != nil {
		return "", err
	}
	path := parsed.EscapedPath()
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	return path, nil
}
