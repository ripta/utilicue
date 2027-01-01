package cue2go

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/build"
	"github.com/ripta/utilicue/pkg/goast/builder"
)

// versionName matches package names such as v1 and v1beta1. They say little on
// their own, and they collide often.
var versionName = regexp.MustCompile(`^v[0-9]+((alpha|beta)[0-9]+)?$`)

// goPackage is a Go package that generated code can import.
type goPackage struct {
	name  string
	alias string
	types map[string]bool
}

// importSet tracks the Go packages that one generated file refers to.
type importSet struct {
	// dir is the output directory. Import paths resolve against its Go module.
	dir string
	// local is the CUE package being generated.
	local *build.Instance
	// taken holds the file-scope names that an import alias must not reuse.
	taken map[string]bool
	pkgs  map[string]*goPackage
}

func newImportSet(dir string, local *build.Instance) *importSet {
	return &importSet{
		dir:   dir,
		local: local,
		taken: map[string]bool{},
		pkgs:  map[string]*goPackage{},
	}
}

// addTo adds an import declaration to the file for each package in use.
func (s *importSet) addTo(file builder.File) builder.File {
	for importPath, pkg := range s.pkgs {
		file = file.AddImport(pkg.alias, importPath)
	}
	return file
}

// qualify returns the qualified Go name of a type in an imported CUE package.
// It fails when there is no Go type with the same import path and name.
func (s *importSet) qualify(inst *build.Instance, p cue.Path) (string, error) {
	// The import path may carry a package qualifier, as in "example.com/foo:bar".
	importPath, _, _ := strings.Cut(inst.ImportPath, ":")

	sels := p.Selectors()
	if len(sels) != 1 || !sels[0].IsDefinition() {
		return "", fmt.Errorf("reference to %v in imported package %q is not a top-level definition", p, importPath)
	}

	pkg, ok := s.pkgs[importPath]
	if !ok {
		var err error
		if pkg, err = loadGoPackage(s.dir, importPath); err != nil {
			return "", fmt.Errorf("imported CUE package %q has no usable Go package: %w", importPath, err)
		}
	}

	name := strings.TrimPrefix(sels[0].String(), "#")
	if !token.IsExported(name) || !pkg.types[name] {
		return "", fmt.Errorf("Go package %q has no exported type %q", importPath, name)
	}

	if !ok {
		pkg.alias = s.newAlias(pkg.name, importPath)
		s.pkgs[importPath] = pkg
	}

	return pkg.alias + "." + name, nil
}

// newAlias picks an unused alias. It prefixes version-like package names with
// the parent directory, such that k8s.io/api/apps/v1 becomes appsv1.
func (s *importSet) newAlias(name, importPath string) string {
	base := name
	if versionName.MatchString(name) {
		parent := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, path.Base(path.Dir(importPath)))
		if token.IsIdentifier(parent + name) {
			base = parent + name
		}
	}

	alias := base
	for i := 2; s.taken[alias]; i++ {
		alias = fmt.Sprintf("%s_%d", base, i)
	}

	s.taken[alias] = true
	return alias
}

// loadGoPackage finds a Go package and the names of the types it declares.
func loadGoPackage(dir, importPath string) (*goPackage, error) {
	cmd := exec.Command("go", "list", "-find", "-json=Dir,Name,GoFiles,CgoFiles", "--", importPath)
	cmd.Dir = dir

	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("go list: %s", bytes.TrimSpace(exit.Stderr))
		}
		return nil, fmt.Errorf("go list: %w", err)
	}

	var info struct {
		Dir      string
		Name     string
		GoFiles  []string
		CgoFiles []string
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("decoding go list output: %w", err)
	}

	pkg := &goPackage{name: info.Name, types: map[string]bool{}}
	fset := token.NewFileSet()
	for _, file := range append(info.GoFiles, info.CgoFiles...) {
		f, err := parser.ParseFile(fset, filepath.Join(info.Dir, file), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				pkg.types[spec.(*ast.TypeSpec).Name.Name] = true
			}
		}
	}

	return pkg, nil
}
