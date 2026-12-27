package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const storePkgPath = "github.com/podhmo/go-classic-mpa-sample/internal/store"

type counts struct {
	direct       int
	viaInterface int
	test         int
}

type occurrence struct {
	key    string
	method string
	kind   string
	test   bool
	file   string
	line   int
	iface  string
}

type storeInfo struct {
	methods map[string]*types.Func
	sigs    map[string]string
}

func typeString(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string {
		if p == nil {
			return ""
		}
		return p.Path()
	})
}

func signatureString(sig *types.Signature) string {
	var b strings.Builder
	writeTuple := func(tuple *types.Tuple) {
		b.WriteByte('(')
		for i := 0; i < tuple.Len(); i++ {
			if i != 0 {
				b.WriteByte(',')
			}
			b.WriteString(typeString(tuple.At(i).Type()))
		}
		b.WriteByte(')')
	}
	writeTuple(sig.Params())
	writeTuple(sig.Results())
	if sig.Variadic() {
		b.WriteString(" variadic")
	}
	return b.String()
}

func isStoreType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	return obj != nil && obj.Name() == "Store" && obj.Pkg() != nil && obj.Pkg().Path() == storePkgPath
}

func interfaceOf(t types.Type) (*types.Interface, types.Type) {
	if iface, ok := t.Underlying().(*types.Interface); ok {
		return iface, t
	}
	return nil, nil
}

func methodSigByName(methods map[string]*types.Func, name string) string {
	m := methods[name]
	if m == nil {
		return ""
	}
	sig, ok := m.Type().(*types.Signature)
	if !ok {
		return ""
	}
	return signatureString(sig)
}

// storeImplements is a structural check. The same source package can be
// type-checked more than once by go/packages (normal and test variants), so
// ordinary types.Implements can fail across those distinct type identities.
func storeImplements(store *storeInfo, iface *types.Interface) bool {
	for i := 0; i < iface.NumMethods(); i++ {
		m := iface.Method(i)
		if !m.Exported() {
			return false
		}
		want := store.methods[m.Name()]
		if want == nil {
			return false
		}
		msig, ok := m.Type().(*types.Signature)
		if !ok || signatureString(msig) != methodSigByName(store.methods, m.Name()) {
			return false
		}
	}
	return true
}

func loadRun(root, tags string) ([]*packages.Package, *storeInfo, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo |
			packages.NeedImports | packages.NeedDeps,
		Dir:   root,
		Tests: true,
	}
	if tags != "" {
		cfg.BuildFlags = []string{"-tags=" + tags}
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, nil, err
	}

	var store *storeInfo
	for _, pkg := range pkgs {
		if pkg.PkgPath != storePkgPath || pkg.Types == nil {
			continue
		}
		obj := pkg.Types.Scope().Lookup("Store")
		named, ok := obj.Type().(*types.Named)
		if !ok {
			continue
		}
		ms := types.NewMethodSet(types.NewPointer(named))
		store = &storeInfo{methods: map[string]*types.Func{}, sigs: map[string]string{}}
		for i := 0; i < ms.Len(); i++ {
			fn, ok := ms.At(i).Obj().(*types.Func)
			if ok && fn.Exported() {
				store.methods[fn.Name()] = fn
			}
		}
		break
	}
	if store == nil {
		return nil, nil, fmt.Errorf("store.Store not found")
	}
	return pkgs, store, nil
}

func main() {
	root := flag.String("root", "../..", "target module root")
	detail := flag.Bool("detail", false, "print occurrence details")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	all := map[string]*counts{}
	seen := map[string]bool{}
	var occurrences []occurrence
	var methodNames []string
	var loadErrs []string

	// Normal files and story/e2e-tagged files cannot all type-check together:
	// markdown_linkify.go is !story while markdown_linkify_story.go is story.
	// Load both configurations and de-duplicate identical source positions.
	for _, tags := range []string{"", "story,e2e"} {
		pkgs, store, err := loadRun(abs, tags)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(methodNames) == 0 {
			for name := range store.methods {
				methodNames = append(methodNames, name)
				all[name] = &counts{}
			}
			sort.Strings(methodNames)
		}
		for _, pkg := range pkgs {
			for _, err := range pkg.Errors {
				loadErrs = append(loadErrs, fmt.Sprintf("tags=%q %s", tags, err))
			}
			for _, file := range pkg.Syntax {
				pos := pkg.Fset.Position(file.Pos())
				if !strings.HasPrefix(pos.Filename, abs+string(os.PathSeparator)) {
					continue
				}
				ast.Inspect(file, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					selection := pkg.TypesInfo.Selections[sel]
					if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
						return true
					}
					fn, ok := selection.Obj().(*types.Func)
					if !ok || !fn.Exported() {
						return true
					}
					name := fn.Name()
					cnt := all[name]
					if cnt == nil {
						return true
					}

					recv := selection.Recv()
					kind := ""
					ifaceName := ""
					if isStoreType(recv) {
						kind = "direct"
					} else if iface, ifaceType := interfaceOf(recv); iface != nil && storeImplements(store, iface) {
						kind = "interface"
						ifaceName = typeString(ifaceType)
					} else {
						return true
					}

					p := pkg.Fset.Position(sel.Pos())
					key := fmt.Sprintf("%s:%d", p.Filename, p.Offset)
					if seen[key] {
						return true
					}
					seen[key] = true
					isTest := strings.HasSuffix(p.Filename, "_test.go")
					if isTest {
						cnt.test++
					} else if kind == "direct" {
						cnt.direct++
					} else {
						cnt.viaInterface++
					}
					occurrences = append(occurrences, occurrence{
						key: key, method: name, kind: kind, test: isTest,
						file: p.Filename, line: p.Line, iface: ifaceName,
					})
					return true
				})
			}
		}
	}

	if len(loadErrs) != 0 {
		for _, e := range loadErrs {
			fmt.Fprintln(os.Stderr, "package error:", e)
		}
		fmt.Fprintln(os.Stderr, "package load errors occurred; results may be incomplete")
		os.Exit(1)
	}

	w := csv.NewWriter(os.Stdout)
	_ = w.Write([]string{"method", "direct", "via_interface", "test"})
	for _, name := range methodNames {
		c := all[name]
		_ = w.Write([]string{name, fmt.Sprint(c.direct), fmt.Sprint(c.viaInterface), fmt.Sprint(c.test)})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if *detail {
		sort.Slice(occurrences, func(i, j int) bool {
			if occurrences[i].file != occurrences[j].file {
				return occurrences[i].file < occurrences[j].file
			}
			return occurrences[i].line < occurrences[j].line
		})
		fmt.Fprintln(os.Stderr, "\nDETAILS")
		for _, oc := range occurrences {
			rel, _ := filepath.Rel(abs, oc.file)
			fmt.Fprintf(os.Stderr, "%s:%d %s %s test=%v iface=%s\n", rel, oc.line, oc.method, oc.kind, oc.test, oc.iface)
		}
	}
}
