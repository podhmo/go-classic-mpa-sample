.PHONY: test test-storybook todo-gc storybook storybook-watch storybook-library storybook-library-watch storybook-laravel storybook-laravel-watch check-declscope

## test: run all tests
test:
	go test ./...

## test-storybook: run storybook tests without Go's test cache (stories are interpreted at runtime)
test-storybook:
	cd cmd/storybook && go test -count=1 ./...

## check-declscope: run pinned declscope exportedness and ownership checks
check-declscope:
	go run github.com/mpyw/declscope/cmd/declscope@v0.28.0 shrink ./...
	GOFLAGS=-tags=story go run github.com/mpyw/declscope/cmd/declscope@v0.28.0 shrink ./...
	go run github.com/mpyw/declscope/cmd/declscope@v0.28.0 ./...
	GOFLAGS=-tags=story go run github.com/mpyw/declscope/cmd/declscope@v0.28.0 ./...

# CLI の E2E: init → register → auth token → serve → zatu/リモート動作確認
test-e2e:
	go test -tags=e2e -v -run 'TestCLIE2E' ./internal/e2etests/

## storybook: serve the internal/web stories on :6006
storybook:
	cd cmd/storybook && go run . -http 127.0.0.1:6006 ../../internal/web

## storybook-watch: storybook + live reload (open pages refresh on file changes)
storybook-watch:
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -watch ../../internal/web

## storybook-library: serve classic and Laravel stories in one index on :6006
storybook-library:
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -book classic=../../internal/web -book laravel=../../internal/laravelstory/stories -app-fallback classic

## storybook-library-watch: unified storybook library + live reload
storybook-library-watch:
	cd cmd/storybook && go run . -http 127.0.0.1:6006 -watch -book classic=../../internal/web -book laravel=../../internal/laravelstory/stories -app-fallback classic

## storybook-laravel: serve only the Laravel migration stories on :6007
storybook-laravel:
	cd cmd/storybook && go run . -http 127.0.0.1:6007 ../../internal/laravelstory/stories

## storybook-laravel-watch: Laravel storybook + live reload
storybook-laravel-watch:
	cd cmd/storybook && go run . -http 127.0.0.1:6007 -watch ../../internal/laravelstory/stories

## todo-gc: move [x] entries from TODO.md to TODO-archive.md, one line per item
todo-gc:
	cd tools/todo-gc && go run . -w ../..
