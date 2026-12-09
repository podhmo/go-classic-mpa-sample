// Command storybook renders "stories" of the issue tracker with minigo,
// without a database or a running server.
//
// A story is an exported func StoryXxx() — or a handler-shaped
// func StoryHttpXxx(w, r) — in a file guarded by a build tag (default
// "story"), so the go toolchain never builds it into the real binary. The
// classic lane interprets internal/web with that tag enabled, while the
// Laravel lane interprets only thin stories and keeps the application behind
// the compiled internal/laravelstory boundary. Story discovery and the render
// loop live in github.com/podhmo/minigo/x/storybook; this command adds the
// binds this application needs (see bindApp) and static-asset serving.
//
//	storybook -list ./internal/web          # list stories
//	storybook ./internal/web StoryIssueList # print one story's body
//	storybook -o out ./internal/web         # write out/index.html + one page per story
//	storybook -http :6006 ./internal/web    # serve them, re-interpreting on every request
//	storybook -http :6006 -watch ./internal/web # …and reload open previews on change
//	storybook -http :6006 -watch -book classic=./internal/web -book laravel=./stories/laravel -app-fallback classic
//	                                          # serve both corpora behind one library index
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/podhmo/minigo/x/storybook"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "storybook: %v\n", err)
		os.Exit(1)
	}
}

type bookSpec struct {
	name string
	dir  string
}

type bookSpecs []bookSpec

func (s *bookSpecs) String() string {
	var parts []string
	for _, spec := range *s {
		parts = append(parts, spec.name+"="+spec.dir)
	}
	return strings.Join(parts, ",")
}

func (s *bookSpecs) Set(value string) error {
	name, dir, ok := strings.Cut(value, "=")
	if !ok || name == "" || dir == "" {
		return fmt.Errorf("book must be name=pkgdir, got %q", value)
	}
	*s = append(*s, bookSpec{name: name, dir: dir})
	return nil
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("storybook", flag.ContinueOnError)
	tag := fs.String("tag", "story", "build tag guarding the story files")
	src := fs.String("src", "", "comma-separated extra packages to interpret from source")
	staticDir := fs.String("static", "", "directory served under /static/ in -http mode (default <pkgdir>/static)")
	list := fs.Bool("list", false, "list stories and exit")
	out := fs.String("o", "", "write index.html and one page per story into this directory")
	addr := fs.String("http", "", "serve the stories on this address (e.g. :6006)")
	watch := fs.Bool("watch", false, "reload open preview pages whenever a file under the package directory changes (-http only)")
	var specs bookSpecs
	fs.Var(&specs, "book", "repeatable name=pkgdir entry in a multi-book library (-http or -list)")
	fallbackName := fs.String("app-fallback", "", "with -book, mount StoryHttpApp from this book as the shared application fallback")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *watch && *addr == "" {
		return errors.New("-watch requires -http")
	}
	var srcPackages []string
	if *src != "" {
		srcPackages = strings.Split(*src, ",")
	}
	if len(specs) != 0 {
		return runLibrary(ctx, libraryOptions{
			specs:        specs,
			tag:          *tag,
			src:          srcPackages,
			fallbackName: *fallbackName,
			list:         *list,
			out:          *out,
			addr:         *addr,
			watch:        *watch,
			args:         fs.Args(),
			staticDir:    *staticDir,
		}, stdout)
	}
	if fs.NArg() < 1 {
		return errors.New("usage: storybook [flags] <pkgdir> [Story]")
	}
	b := &Book{Book: &storybook.Book{Dir: fs.Arg(0), Tag: *tag, Setup: bindApp, Static: *staticDir}}
	b.Fallback = b.appHandler()
	b.Src = srcPackages
	stories, err := b.Stories()
	if *list {
		for _, s := range stories {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", s.Name, s.Pos, s.Doc)
		}
		// Story funcs outside the tag guard are invisible to discovery;
		// name them instead of dropping them silently — even when
		// discovery itself failed (no stories under the tag), matching
		// what the index reports.
		if excluded, e := b.Excluded(); e == nil {
			for _, s := range excluded {
				fmt.Fprintf(os.Stderr, "storybook: skipped %s (%s) — not in a //go:build %s file\n", s.Name, s.Pos, *tag)
			}
		}
		return err
	}
	// -http alone tolerates a discovery failure: the server starts anyway
	// and the index shows the error, so a book with no stories yet (or one
	// being added live) still serves. Combined with -o or a bare render
	// the error stays fatal — those modes would otherwise succeed on an
	// empty book.
	if err != nil && (*addr == "" || *out != "") {
		return err
	}
	switch {
	case *out != "":
		return b.Export(ctx, *out, stories)
	case *addr != "":
		if err != nil {
			slog.WarnContext(ctx, "story discovery failed; serving anyway", "err", err)
		}
		if *watch {
			if err := b.Watch(ctx, 300*time.Millisecond, b.StaticDir()); err != nil {
				return err
			}
		}
		slog.InfoContext(ctx, "serving stories", "addr", *addr, "dir", b.Dir, "stories", len(stories), "watch", *watch)
		fmt.Fprintf(stdout, "storybook: http://%s\n", browsableAddr(*addr))
		return http.ListenAndServe(*addr, b.Handler())
	case fs.NArg() >= 2:
		res, err := b.Render(ctx, fs.Arg(1))
		if err != nil {
			return err
		}
		_, err = stdout.Write(res.Body)
		return err
	default:
		return errors.New("one of -list, -o, -http or a story name is required")
	}
}

type libraryOptions struct {
	specs        bookSpecs
	tag          string
	src          []string
	fallbackName string
	list         bool
	out          string
	addr         string
	watch        bool
	args         []string
	staticDir    string
}

func applicationStaticDir(bookDir string) string {
	if abs, err := filepath.Abs(bookDir); err == nil {
		candidate := filepath.Join(filepath.Dir(filepath.Dir(abs)), "resources", "static")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	for _, candidate := range []string{"../../resources/static", "resources/static"} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return "../../resources/static"
}

func newLibrary(specs bookSpecs, tag string, src []string, fallbackName string) (*storybook.Library, error) {
	entries := make([]storybook.LibraryEntry, 0, len(specs))
	books := make(map[string]*Book, len(specs))
	for _, spec := range specs {
		if strings.Contains(spec.name, "/") {
			return nil, fmt.Errorf("book name %q must not contain /", spec.name)
		}
		if books[spec.name] != nil {
			return nil, fmt.Errorf("duplicate book name %q", spec.name)
		}
		book := &storybook.Book{Dir: spec.dir, Tag: tag, Setup: bindApp}
		if spec.name == "classic" {
			book.Static = applicationStaticDir(spec.dir)
		}
		b := &Book{Book: book}
		b.Src = src
		entries = append(entries, storybook.LibraryEntry{Name: spec.name, Book: b.Book})
		books[spec.name] = b
	}
	lib := &storybook.Library{Entries: entries}
	if fallbackName != "" {
		b, ok := books[fallbackName]
		if !ok {
			return nil, fmt.Errorf("app fallback book %q is not one of the -book entries", fallbackName)
		}
		// Library has one shared fallback because application routes are
		// absolute same-origin paths. This repository mounts classic there;
		// only the non-conflicting live endpoints needed by Laravel fixture
		// pages are claimed before it. Full application routes still cannot
		// have two meanings on one origin.
		lib.Fallback = withLaravelLiveFixtures(b.appHandlerWith(lib))
	}
	return lib, nil
}

func runLibrary(ctx context.Context, opts libraryOptions, stdout io.Writer) error {
	if len(opts.args) != 0 {
		return errors.New("-book mode does not take positional pkgdir or story arguments")
	}
	if opts.staticDir != "" {
		return errors.New("-static cannot be shared by -book entries; use each book's <dir>/static")
	}
	if opts.out != "" {
		return errors.New("multi-book static export is not supported by x/storybook yet")
	}
	if !opts.list && opts.addr == "" {
		return errors.New("-book mode requires -http or -list")
	}
	lib, err := newLibrary(opts.specs, opts.tag, opts.src, opts.fallbackName)
	if err != nil {
		return err
	}
	stories, storyErr := lib.Stories()
	if opts.list {
		for _, s := range stories {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", s.Key(), s.Pos, s.Doc)
		}
		if excluded, e := lib.Excluded(); e == nil {
			for _, s := range excluded {
				fmt.Fprintf(os.Stderr, "storybook: skipped %s (%s) — not in a //go:build %s file\n", s.Key(), s.Pos, opts.tag)
			}
		}
		return storyErr
	}
	if storyErr != nil {
		slog.WarnContext(ctx, "story discovery failed; serving anyway", "err", storyErr)
	}
	if opts.watch {
		if err := lib.Watch(ctx, 300*time.Millisecond); err != nil {
			return err
		}
	}
	slog.InfoContext(ctx, "serving storybook library", "addr", opts.addr, "books", len(opts.specs), "stories", len(stories), "watch", opts.watch, "fallback", opts.fallbackName)
	fmt.Fprintf(stdout, "storybook library: http://%s\n", browsableAddr(opts.addr))
	return http.ListenAndServe(opts.addr, lib.Handler())
}

func browsableAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
