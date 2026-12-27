package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type location struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Test bool   `json:"test"`
}

type result struct {
	Refs         []location        `json:"refs"`
	ViaInterface []location        `json:"via_interface"`
	Undecided    []json.RawMessage `json:"undecided"`
}

type response struct {
	Results []result `json:"results"`
	Notes   []string `json:"notes"`
	Errors  []string `json:"errors"`
}

type counts struct {
	direct, viaInterface, test int
}

func main() {
	rootFlag := flag.String("root", "../..", "path to repository root")
	flag.Parse()
	root, err := filepath.Abs(*rootFlag)
	fatalIf(err)

	methods, err := storeMethods(filepath.Join(root, "internal", "store"))
	fatalIf(err)

	out := csv.NewWriter(os.Stdout)
	fatalIf(out.Write([]string{"method", "direct", "via_interface", "test"}))
	for _, method := range methods {
		got, err := references(root, method)
		fatalIf(err)
		c := classify(got)
		fatalIf(out.Write([]string{method, fmt.Sprint(c.direct), fmt.Sprint(c.viaInterface), fmt.Sprint(c.test)}))
	}
	out.Flush()
	fatalIf(out.Error())
}

func storeMethods(dir string) ([]string, error) {
	fset := token.NewFileSet()
	seen := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !ast.IsExported(fn.Name.Name) || len(fn.Recv.List) != 1 {
				continue
			}
			t := fn.Recv.List[0].Type
			if star, ok := t.(*ast.StarExpr); ok {
				t = star.X
			}
			if id, ok := t.(*ast.Ident); ok && id.Name == "Store" {
				seen[fn.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	methods := make([]string, 0, len(seen))
	for name := range seen {
		methods = append(methods, name)
	}
	sort.Strings(methods)
	return methods, nil
}

func references(root, method string) (result, error) {
	// Story and e2e files are mutually excluded from the default set. Union
	// their locations so every module source file contributes at most once.
	merged := result{}
	for _, tags := range []string{"", "story", "e2e"} {
		args := []string{"inspect", "refs", "--json"}
		if tags != "" {
			args = append(args, "--tags", tags)
		}
		args = append(args, "Store."+method)
		cmd := exec.Command("minigo", args...)
		cmd.Dir = root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if err != nil {
			return result{}, fmt.Errorf("minigo %v: %w: %s", args, err, stderr.String())
		}
		var parsed response
		if err := json.Unmarshal(stdout, &parsed); err != nil {
			return result{}, fmt.Errorf("decode minigo output for %s: %w", method, err)
		}
		if len(parsed.Errors) != 0 {
			return result{}, fmt.Errorf("minigo errors for %s: %s", method, strings.Join(parsed.Errors, "; "))
		}
		if len(parsed.Results) != 1 {
			return result{}, fmt.Errorf("minigo returned %d results for Store.%s", len(parsed.Results), method)
		}
		merged.Refs = appendUnique(merged.Refs, parsed.Results[0].Refs)
		merged.ViaInterface = appendUnique(merged.ViaInterface, parsed.Results[0].ViaInterface)
		merged.Undecided = append(merged.Undecided, parsed.Results[0].Undecided...)
	}
	if len(merged.Undecided) != 0 {
		return result{}, fmt.Errorf("minigo left undecided references for Store.%s: %s", method, merged.Undecided)
	}
	return merged, nil
}

func appendUnique(dst, src []location) []location {
	seen := make(map[string]bool, len(dst))
	for _, loc := range dst {
		seen[loc.File+":"+fmt.Sprint(loc.Line)] = true
	}
	for _, loc := range src {
		key := loc.File + ":" + fmt.Sprint(loc.Line)
		if !seen[key] {
			dst = append(dst, loc)
			seen[key] = true
		}
	}
	return dst
}

func classify(r result) counts {
	var c counts
	for _, ref := range r.Refs {
		if ref.Test || strings.HasSuffix(ref.File, "_test.go") {
			c.test++
		} else {
			c.direct++
		}
	}
	for _, ref := range r.ViaInterface {
		if ref.Test || strings.HasSuffix(ref.File, "_test.go") {
			c.test++
		} else {
			c.viaInterface++
		}
	}
	return c
}

func fatalIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
