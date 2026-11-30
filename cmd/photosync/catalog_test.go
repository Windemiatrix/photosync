package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// parseDirs takes dirs from the module root: go test runs in the package
// directory, two levels below it.
func parseDirs(t *testing.T, dirs ...string) map[string]*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files[path], err = parser.ParseFile(fset, path, nil, 0)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// inCatalog relies on T and N giving back a key that the catalog lacks.
func inCatalog(c i18n.Catalog, fn, key string) bool {
	if fn == "T" {
		return c.T(key) != key
	}
	return c.N(key, 1) != key+".one" && c.N(key, 2) != key+".few" && c.N(key, 5) != key+".many"
}

func TestCatalogKeys(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	calls := 0
	for path, f := range parseDirs(t, "cmd", "internal/app", "internal/adapters") {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, isSel := call.Fun.(*ast.SelectorExpr)
			lit, isLit := call.Args[0].(*ast.BasicLit)
			if !isSel || (sel.Sel.Name != "T" && sel.Sel.Name != "N") || !isLit || lit.Kind != token.STRING {
				return true
			}
			calls++
			key, err := strconv.Unquote(lit.Value)
			if err != nil || !inCatalog(ru, sel.Sel.Name, key) {
				t.Errorf("%s: %s(%s): no such key in ru", path, sel.Sel.Name, lit.Value)
			}
			return true
		})
	}
	if calls == 0 {
		t.Fatal("no call of T or N with a literal key: the walk missed the sources")
	}
}

var twoWords = regexp.MustCompile(`[A-Za-z]{2,} [A-Za-z]{2,}`)

// textExceptions maps a literal that looks like text for people to the reason
// why it is not one.
var textExceptions = map[string]string{}

func TestNoTextLiterals(t *testing.T) {
	t.Parallel()

	cyrillic := func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }
	literals := 0
	for path, f := range parseDirs(t, "cmd", "internal/app") {
		ast.Inspect(f, func(n ast.Node) bool {
			if _, ok := n.(*ast.ImportSpec); ok {
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			literals++
			s, err := strconv.Unquote(lit.Value)
			if _, ok := textExceptions[s]; ok {
				return true
			}
			if err != nil || strings.ContainsFunc(s, cyrillic) || twoWords.MatchString(s) {
				t.Errorf("%s: %s reads as text for people: it belongs in the catalog", path, lit.Value)
			}
			return true
		})
	}
	if literals == 0 {
		t.Fatal("no string literal: the walk missed the sources")
	}
}
