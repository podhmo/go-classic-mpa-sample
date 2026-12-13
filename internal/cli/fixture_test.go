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
	o.Stdout = &out
	o.Stderr = &errBuf
	if o.Stdin == nil {
		o.Stdin = strings.NewReader("")
	}
	code = Run(context.Background(), o)
	return code, out.String(), errBuf.String()
}

// localOptions points every command at dbPath's temp database.
func localOptions(t *testing.T, dbPath string) Options {
	t.Helper()
	return Options{
		OpenLocal: func(ctx context.Context, _ string, ws string) (Backend, io.Closer, error) {
			st, err := store.Open(dbPath)
			if err != nil {
				return nil, nil, err
			}
			be, err := st.In(ctx, ws)
			if err != nil {
				st.Close()
				return nil, nil, err
			}
			return be, st, nil
		},
		OpenTokenStore: func(string) (TokenStore, error) {
			return store.Open(dbPath)
		},
		OpenRemote: func(string, string, string) (Backend, error) {
			t.Fatal("remote backend used in local-mode test")
			return nil, nil
		},
		OpenBrowser: func(string) error {
			t.Fatal("browser used without -w")
			return nil
		},
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
