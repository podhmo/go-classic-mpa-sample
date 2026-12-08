package main

import (
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"

	"github.com/podhmo/minigo"
	"github.com/podhmo/minigo/resolve"

	"github.com/podhmo/go-classic-mpa-sample/internal/laravelstory"
)

// appStory is the handler-shaped story that routes a request through the
// app's real mux (internal/web/story_pages.go: StoryHttpApp → New(storyStore{})).
const appStory = "StoryHttpApp"

// appEngine lazily builds a second base engine for the app mount. It
// can't share the Book's engine (storybook.Book.base is unexported), so
// the same build options and Setup hook are applied here; the two
// engines coexist, each forking a fresh session per request.
func (b *Book) appEngine() (*minigo.Engine, string, error) {
	b.appOnce.Do(func() {
		dir, err := filepath.Abs(b.Dir)
		if err != nil {
			b.appErr = err
			return
		}
		opts := []minigo.Option{minigo.WithBuildConfig(resolve.BuildConfig{Tags: []string{b.Tag}})}
		if len(b.Src) > 0 {
			modes := map[string]minigo.PackageMode{}
			for _, p := range b.Src {
				modes[p] = minigo.ModeSource
			}
			opts = append(opts, minigo.WithPackageModes(modes))
		}
		b.appEng = minigo.NewEngine(dir, opts...)
		b.appDir = dir
		if b.Setup != nil {
			b.appErr = b.Setup(b.appEng)
		}
	})
	return b.appEng, b.appDir, b.appErr
}

type livePage interface {
	AppendLiveReload(http.Header, []byte) []byte
	ScriptTag() template.HTML
}

// appHandler is the catch-all mounted at "/": every request not claimed
// by the storybook chrome (index, /story, /grid, /static, live reload)
// goes through the app's real mux via the StoryHttpApp story. That makes
// the storybook a fake-data instance of the whole app — enough for
// browser JavaScript like partial-submit.js's fetch → fragment → DOM
// swap to run end to end, which a single-story render cannot exercise
// (the fetch needs a live endpoint to hit).
func (b *Book) appHandler() http.Handler {
	return b.appHandlerWith(b)
}

// appHandlerWith is appHandler with the live-reload owner separated from
// the book whose application mux is mounted. In library mode the library
// owns the reload broadcaster shared by every book, while the fallback app
// still comes from one entry (classic in this repository).
func (b *Book) appHandlerWith(live livePage) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eng, dir, err := b.appEngine()
		if err != nil {
			errorPage(w, http.StatusInternalServerError, err, live)
			return
		}
		s := eng.NewSession()
		pkg, err := s.Package(r.Context(), dir)
		if err != nil {
			errorPage(w, http.StatusInternalServerError, err, live)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/events") {
			// SSE endpoints must write through to the client. Buffering them in
			// a recorder would never complete, and the recorder cannot lift
			// the server's write deadline or flush frames.
			if _, err := s.Call(r.Context(), pkg, appStory, w, r); err != nil {
				errorPage(w, http.StatusInternalServerError, fmt.Errorf("%s: %w", appStory, err), live)
			}
			return
		}

		rec := httptest.NewRecorder()
		if _, err := s.Call(r.Context(), pkg, appStory, rec, r); err != nil {
			errorPage(w, http.StatusInternalServerError, fmt.Errorf("%s: %w", appStory, err), live)
			return
		}
		res := rec.Result()
		h := w.Header()
		for k, vs := range res.Header {
			h[k] = vs
		}
		if rec.Body.Len() > 0 && h.Get("Content-Type") == "" {
			h.Set("Content-Type", "text/html; charset=utf-8")
		}
		// Live reload on app pages too: source and template edits
		// re-render on the next request, so watching pages should
		// refresh themselves like the story pages do.
		body := live.AppendLiveReload(h, rec.Body.Bytes())
		w.WriteHeader(res.StatusCode)
		w.Write(body)
	})
}

// withLaravelLiveFixtures handles only the Laravel fixture live-update
// endpoints before delegating to the classic application fallback. The
// selection happens inside laravelstory: unclaimed list routes plus detail
// routes for IDs that exist in the Laravel fixture corpus.
func withLaravelLiveFixtures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if laravelstory.ServeLiveFixture(w, r) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (b *Book) errorPage(w http.ResponseWriter, status int, err error) {
	errorPage(w, status, err, b)
}

// errorPage mirrors the library's error page: an HTML page carrying the
// reload script while watching — a page that loses the script never
// rejoins the reload loop — and plain text otherwise.
func errorPage(w http.ResponseWriter, status int, err error, live livePage) {
	if tag := live.ScriptTag(); tag != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		fmt.Fprintf(w, "<pre>%s</pre>%s", template.HTMLEscapeString(err.Error()), tag)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, err)
}
