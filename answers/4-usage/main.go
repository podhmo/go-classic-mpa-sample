package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"unicode"
)

type outlineOutput struct {
	Results []struct {
		Decls []outlineDecl `json:"decls"`
	} `json:"results"`
	Notes  []string `json:"notes"`
	Errors []string `json:"errors"`
}

type outlineDecl struct {
	Symbol  string        `json:"symbol"`
	Kind    string        `json:"kind"`
	Members []outlineDecl `json:"members"`
}

type refsOutput struct {
	Results []refsEntry `json:"results"`
	Notes   []string    `json:"notes"`
	Errors  []string    `json:"errors"`
}

type refsEntry struct {
	Symbol       string `json:"symbol"`
	Refs         []ref  `json:"refs"`
	ViaInterface []ref  `json:"via_interface"`
	Undecided    []ref  `json:"undecided"`
}

type ref struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	In        string `json:"in"`
	Test      bool   `json:"test"`
	Text      string `json:"text"`
	Interface string `json:"interface"`
	Reason    string `json:"reason"`
}

const storeMethodPrefix = "github.com/podhmo/go-classic-mpa-sample/internal/store.Store."

func main() {
	repoDir := flag.String("repo", ".", "path to go-classic-mpa-sample repository root")
	outPath := flag.String("out", "", "output CSV path (default: stdout)")
	alsoTags := flag.String("also-tags", "e2e,story", "comma-separated extra build tags passed to minigo inspect refs (empty to disable)")
	flag.Parse()

	methods, err := listStoreMethods(*repoDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listStoreMethods: %v\n", err)
		os.Exit(1)
	}
	if len(methods) == 0 {
		fmt.Fprintln(os.Stderr, "no exported methods found on *store.Store")
		os.Exit(1)
	}

	args := []string{"inspect", "refs", "--json", "--limit", "0"}
	if *alsoTags != "" {
		for _, tag := range strings.Split(*alsoTags, ",") {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				args = append(args, "--also-tags", tag)
			}
		}
	}
	for _, m := range methods {
		args = append(args, "./internal/store.Store."+m)
	}

	raw, err := runMinigo(*repoDir, args...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "minigo inspect refs: %v\n", err)
		os.Exit(1)
	}
	var ro refsOutput
	if err := json.Unmarshal(raw, &ro); err != nil {
		fmt.Fprintf(os.Stderr, "parse refs json: %v\n", err)
		os.Exit(1)
	}
	for _, n := range ro.Notes {
		fmt.Fprintf(os.Stderr, "note: %s\n", n)
	}
	for _, e := range ro.Errors {
		fmt.Fprintf(os.Stderr, "error: %s\n", e)
	}

	type counts struct {
		direct       int
		viaInterface int
		test         int
	}
	byMethod := make(map[string]*counts, len(methods))
	for _, m := range methods {
		byMethod[m] = &counts{}
	}

	undecidedCount := 0
	for _, res := range ro.Results {
		name := strings.TrimPrefix(res.Symbol, storeMethodPrefix)
		c, ok := byMethod[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "unexpected symbol in output: %s\n", res.Symbol)
			continue
		}
		for _, r := range res.Refs {
			if r.Test {
				c.test++
			} else {
				c.direct++
			}
		}
		for _, r := range res.ViaInterface {
			if r.Test {
				c.test++
			} else {
				c.viaInterface++
			}
		}
		for _, u := range res.Undecided {
			undecidedCount++
			fmt.Fprintf(os.Stderr, "undecided: %s at %s:%d:%d (%s): %s\n", name, u.File, u.Line, u.Column, u.Reason, u.Text)
		}
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"method", "direct", "via_interface", "test"}); err != nil {
		fmt.Fprintf(os.Stderr, "csv header: %v\n", err)
		os.Exit(1)
	}
	for _, m := range methods {
		c := byMethod[m]
		if err := w.Write([]string{
			m,
			fmt.Sprint(c.direct),
			fmt.Sprint(c.viaInterface),
			fmt.Sprint(c.test),
		}); err != nil {
			fmt.Fprintf(os.Stderr, "csv row %s: %v\n", m, err)
			os.Exit(1)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		fmt.Fprintf(os.Stderr, "csv flush: %v\n", err)
		os.Exit(1)
	}

	if *outPath != "" {
		if err := os.WriteFile(*outPath, buf.Bytes(), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", *outPath, err)
			os.Exit(1)
		}
	} else {
		_, _ = os.Stdout.Write(buf.Bytes())
	}
	fmt.Fprintf(os.Stderr, "done: %d methods, %d undecided\n", len(methods), undecidedCount)
}

func listStoreMethods(repoDir string) ([]string, error) {
	raw, err := runMinigo(repoDir, "inspect", "outline", "--json", "./internal/store")
	if err != nil {
		return nil, err
	}
	var oo outlineOutput
	if err := json.Unmarshal(raw, &oo); err != nil {
		return nil, fmt.Errorf("parse outline json: %w", err)
	}
	seen := map[string]bool{}
	var collect func(d outlineDecl)
	collect = func(d outlineDecl) {
		if d.Kind == "method" && strings.HasPrefix(d.Symbol, storeMethodPrefix) {
			name := strings.TrimPrefix(d.Symbol, storeMethodPrefix)
			if isExported(name) {
				seen[name] = true
			}
		}
		for _, m := range d.Members {
			collect(m)
		}
	}
	for _, r := range oo.Results {
		for _, d := range r.Decls {
			collect(d)
		}
	}
	methods := make([]string, 0, len(seen))
	for m := range seen {
		methods = append(methods, m)
	}
	sort.Strings(methods)
	return methods, nil
}

func isExported(name string) bool {
	if name == "" {
		return false
	}
	r := []rune(name)[0]
	return unicode.IsUpper(r)
}

func runMinigo(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("minigo", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
