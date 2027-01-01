package builder

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
)

type File struct {
	name    string
	imports map[string]string
	decls   []ast.Decl
}

func NewFile(name string) File {
	return File{
		name: name,
	}
}

func (f File) AddDecl(d Declarer) File {
	f.decls = append(f.decls, d.AsDecl())
	return f
}

// AddImport imports the package at path under the given alias.
func (f File) AddImport(alias, path string) File {
	imports := map[string]string{path: alias}
	for p, a := range f.imports {
		if p != path {
			imports[p] = a
		}
	}

	f.imports = imports
	return f
}

func (f File) AsFileNode() *ast.File {
	decls := f.decls
	if len(f.imports) > 0 {
		decls = append([]ast.Decl{f.importDecl()}, decls...)
	}

	return &ast.File{
		Name:  ast.NewIdent(f.name),
		Decls: decls,
	}
}

// importDecl sorts imports by path, so that the output is stable.
func (f File) importDecl() ast.Decl {
	paths := make([]string, 0, len(f.imports))
	for path := range f.imports {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	decl := &ast.GenDecl{Tok: token.IMPORT}
	for _, path := range paths {
		decl.Specs = append(decl.Specs, &ast.ImportSpec{
			Name: ast.NewIdent(f.imports[path]),
			Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(path)},
		})
	}

	return decl
}
