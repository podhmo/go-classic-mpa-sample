.PHONY: test test-storybook todo-gc ensure-minigo setup-minigo storybook storybook-watch storybook-library storybook-library-watch storybook-laravel storybook-laravel-watch

## test: run all tests
test:
	go test ./...

## test-storybook: run storybook tests without Go's test cache (stories are interpreted at runtime)
test-storybook: setup-minigo
	cd cmd/storybook && go test -count=1 ./...

# CLI の E2E: init → register → auth token → serve → zatu/リモート動作確認
test-e2e:
	go test -tags=e2e -v -run 'TestCLIE2E' ./internal/e2etests/

## ensure-minigo: clone minigo (unstable, not yet published) into third_party/ when missing
ensure-minigo:
	@if [ ! -e third_party/minigo/.git ]; then \
		if [ -d third_party/minigo ]; then \
			echo "error: third_party/minigo exists but is not the minigo clone" >&2; exit 1; \
		fi; \
		git clone --depth 1 https://github.com/podhmo/minigo third_party/minigo; \
	fi

## setup-minigo: ensure minigo exists, fast-forwarding it when it is a plain main checkout
setup-minigo: ensure-minigo
	@if [ "$$(git -C third_party/minigo rev-parse --abbrev-ref HEAD)" = "main" ] && \
	     grep -q '^module github.com/podhmo/minigo' third_party/minigo/go.mod 2>/dev/null; then \
		git -C third_party/minigo pull --ff-only || \
		echo "warning: third_party/minigo could not be updated; using the existing checkout"; \
	fi

## storybook: serve the internal/web stories on :6006 (needs `make setup-minigo` first)
storybook: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -static ../../resources/static ../../internal/web

## storybook-watch: storybook + live reload (open pages refresh on file changes)
storybook-watch: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -watch -static ../../resources/static ../../internal/web

## storybook-library: serve classic and Laravel stories in one index on :6006
storybook-library: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -book classic=../../internal/web -book laravel=../../stories/laravel -app-fallback classic

## storybook-library-watch: unified storybook library + live reload
storybook-library-watch: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -watch -book classic=../../internal/web -book laravel=../../stories/laravel -app-fallback classic

## storybook-laravel: serve only the Laravel migration stories on :6007
storybook-laravel: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6007 -static ../../resources/static ../../stories/laravel

## storybook-laravel-watch: Laravel storybook + live reload
storybook-laravel-watch: setup-minigo
	cd cmd/storybook && go run . -http 127.0.0.1:6007 -watch -static ../../resources/static ../../stories/laravel

## todo-gc: move [x] entries from TODO.md to TODO-archive.md, one line per item
todo-gc:
	cd tools/todo-gc && go run . -w ../..
