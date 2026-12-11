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
	if path == "" {
		path = "/"
	}
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	return path, nil
}

// MustPath is Path for server-side URL builders where a missing or invalid
// named route is a programmer/configuration error rather than user input.
func MustPath(ctx context.Context, name string, params ...any) string {
	path, err := Path(ctx, name, params...)
	if err != nil {
		panic(err)
	}
	return path
}
