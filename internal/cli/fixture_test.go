//declscope:shared

package cli

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// run exercises the CLI against a real store in a temp DB via the Options
// seams — the same path main takes minus the os.Args dance.
func run(t *testing.T, o Options, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	o.Args = args
	o.stdout = &out
	o.stderr = &errBuf
	if o.stdin == nil {
		o.stdin = strings.NewReader("")
	}
	code = Run(context.Background(), o)
	return code, out.String(), errBuf.String()
}

// localOptions points every command at dbPath's temp database.
func localOptions(t *testing.T, dbPath string) Options {
	t.Helper()
	return Options{
		openLocal: func(ctx context.Context, _ string, ws, as string) (backendSet, io.Closer, error) {
			st, err := store.Open(dbPath)
			if err != nil {
				return backendSet{}, nil, err
			}
			be, err := localBackendSet(ctx, st, ws, as)
			if err != nil {
				st.Close()
				return backendSet{}, nil, err
			}
			return be, st, nil
		},
		openTokenStoreFunc: func(string) (tokenStore, error) {
			return store.Open(dbPath)
		},
		openRemote: func(string, string, string) (backendSet, error) {
			t.Fatal("remote backend used in local-mode test")
			return backendSet{}, nil
		},
		openBrowser: func(string) error {
			t.Fatal("browser used without -w")
			return nil
		},
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
