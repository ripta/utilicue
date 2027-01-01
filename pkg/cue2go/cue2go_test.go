package cue2go

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

var update = flag.Bool("update", false, "rewrite the expected output files")

// generateIn runs the generator from inside dir, as go generate does.
func generateIn(t *testing.T, dir string, mode ExportModeFlag) ([]byte, error) {
	t.Helper()

	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(abs); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	}()

	gen := &Generator{ExportMode: mode}
	return gen.generate(abs)
}

// TestGenerate compares the output with the committed file, and then compiles
// that file.
func TestGenerate(t *testing.T) {
	tests := []struct {
		dir  string
		mode ExportModeFlag
	}{
		{"../../examples/db", ExportModeRespectSource},
		{"../../examples/kube_deployment", ExportModeAll},
		{"../../examples/super_app", ExportModeAll},
		{"testdata/alias", ExportModeRespectSource},
		{"testdata/unresolved", ExportModeAll},
		{"testdata/floats", ExportModeRespectSource},
		{"testdata/keyword", ExportModeAll},
	}

	for _, tt := range tests {
		t.Run(filepath.Base(tt.dir), func(t *testing.T) {
			got, err := generateIn(t, tt.dir, tt.mode)
			if err != nil {
				t.Fatal(err)
			}

			file := filepath.Join(tt.dir, outputName)
			if *update {
				if err := os.WriteFile(file, got, 0644); err != nil {
					t.Fatal(err)
				}
			}

			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Errorf("%s is out of date; rerun with -update if the change is intended\ngot:\n%s\nwant:\n%s", file, got, want)
			}

			cmd := exec.Command("go", "build", ".")
			cmd.Dir = tt.dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("generated code does not compile: %v\n%s", err, out)
			}
		})
	}
}

func TestGenerateErrors(t *testing.T) {
	tests := []struct {
		dir  string
		mode ExportModeFlag
		want string
	}{
		{"missing_package", ExportModeAll, "has no usable Go package"},
		{"missing_type", ExportModeAll, `has no exported type "CUEOnly"`},
		{"no_element_type", ExportModeAll, "unsupported kind _|_"},
		{"conflict", ExportModeAll, "conflicting values"},
		{"keyword", ExportModeRespectSource, `name "type" is a Go keyword`},
		{"invalid_name", ExportModeAll, `name "My-field" is not a valid Go identifier`},
	}

	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			out, err := generateIn(t, filepath.Join("testdata", tt.dir), tt.mode)
			if err == nil {
				t.Fatalf("expected an error, got output:\n%s", out)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("expected error containing %q, got: %v", tt.want, err)
			}
		})
	}
}

// TestIsUnresolvedMap covers conflicts directly, because CUE rejects most of
// them while loading.
func TestIsUnresolvedMap(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"unresolved key", `name: string, m: [string]: int, m: (name): 1`, true},
		{"no element type", `name: string, m: (name): 1`, false},
		{"conflict", `m: [string]: int, m: a: "x"`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := cuecontext.New().CompileString(tt.src).LookupPath(cue.ParsePath("m"))
			if got := isUnresolvedMap(v); got != tt.want {
				t.Errorf("isUnresolvedMap() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewAlias(t *testing.T) {
	set := newImportSet("", nil)
	set.taken["corev1"] = true

	// Aliases depend on those already handed out, so the order matters.
	tests := []struct {
		name, path, want string
	}{
		{"v1", "k8s.io/api/apps/v1", "appsv1"},
		{"v1", "example.com/apps/v1", "appsv1_2"},
		{"v1", "k8s.io/api/core/v1", "corev1_2"},
		{"v1beta1", "example.com/my-group/v1beta1", "mygroupv1beta1"},
		{"v1", "example.com/3d/v1", "v1"},
		{"resource", "k8s.io/apimachinery/pkg/api/resource", "resource"},
	}

	for _, tt := range tests {
		if got := set.newAlias(tt.name, tt.path); got != tt.want {
			t.Errorf("newAlias(%q, %q) = %q, want %q", tt.name, tt.path, got, tt.want)
		}
	}
}
