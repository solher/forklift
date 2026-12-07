package files

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
)

// Tests share the package-level files and templates maps, so they must not run in parallel.
func resetPackageState(t *testing.T) {
	t.Helper()
	files = map[string]string{}
	templates = template.New("root")
	t.Cleanup(func() {
		files = map[string]string{}
		templates = template.New("root")
	})
}

func writeFixtures(t *testing.T, fixtures map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range fixtures {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// gzipBase64 mirrors what the forklift generator passes to Add.
func gzipBase64(t *testing.T, content string) string {
	t.Helper()
	buf := bytes.Buffer{}
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestAbsFile_ExpandsNestedIncludesRelativeToIncludingFile(t *testing.T) {
	resetPackageState(t)
	dir := writeFixtures(t, map[string]string{
		"a.sql":     `A {{include "sub/b.sql"}}`,
		"sub/b.sql": `B {{include "c.sql"}}`,
		"sub/c.sql": `C`,
	})

	got := AbsFile(filepath.Join(dir, "a.sql"))

	if want := "A B C"; got != want {
		t.Errorf("AbsFile() = %q, want %q", got, want)
	}
}

func TestAbsFile_PanicsOnMissingIncludeWithIncluder(t *testing.T) {
	resetPackageState(t)
	dir := writeFixtures(t, map[string]string{
		"a.sql": `{{include "b.sql"}}`,
		"b.sql": `{{include "missing.sql"}}`,
	})

	defer func() {
		msg := fmt.Sprint(recover())
		for _, want := range []string{filepath.Join(dir, "b.sql"), filepath.Join(dir, "missing.sql")} {
			if !strings.Contains(msg, want) {
				t.Errorf("panic = %q, want it to contain %q", msg, want)
			}
		}
	}()
	AbsFile(filepath.Join(dir, "a.sql"))
}

func TestLoadAllTemplates_ExpandsNestedIncludes(t *testing.T) {
	resetPackageState(t)
	// Not created on disk: includes must resolve from the embedded map.
	dir := filepath.Join(t.TempDir(), "embedded")
	Add(filepath.Join(dir, "a.sql"), gzipBase64(t, `A {{.Name}} {{include "sub/b.sql"}}`))
	Add(filepath.Join(dir, "sub/b.sql"), gzipBase64(t, `B {{include "c.sql"}}`))
	Add(filepath.Join(dir, "sub/c.sql"), gzipBase64(t, `C`))

	LoadAllTemplates()

	if got, want := AbsFile(filepath.Join(dir, "a.sql")), "A {{.Name}} B C"; got != want {
		t.Errorf("AbsFile() = %q, want %q", got, want)
	}
	got := AbsTemplate(filepath.Join(dir, "a.sql"), map[string]string{"Name": "x"})
	if want := "A x B C"; got != want {
		t.Errorf("AbsTemplate() = %q, want %q", got, want)
	}
}

func TestAbsFile_PanicsOnIncludeCycle(t *testing.T) {
	resetPackageState(t)
	dir := writeFixtures(t, map[string]string{
		"a.sql": `{{include "b.sql"}}`,
		"b.sql": `{{include "a.sql"}}`,
	})

	defer func() {
		msg := fmt.Sprint(recover())
		a, b := filepath.Join(dir, "a.sql"), filepath.Join(dir, "b.sql")
		if want := "include cycle: " + a + " -> " + b + " -> " + a; !strings.Contains(msg, want) {
			t.Errorf("panic = %q, want it to contain %q", msg, want)
		}
	}()
	AbsFile(filepath.Join(dir, "a.sql"))
}

func TestAbsFile_ExpandsSharedIncludeInEachBranch(t *testing.T) {
	resetPackageState(t)
	dir := writeFixtures(t, map[string]string{
		"a.sql": `{{include "b.sql"}} {{include "c.sql"}}`,
		"b.sql": `B {{include "d.sql"}}`,
		"c.sql": `C {{include "d.sql"}}`,
		"d.sql": `D`,
	})

	if got, want := AbsFile(filepath.Join(dir, "a.sql")), "B D C D"; got != want {
		t.Errorf("AbsFile() = %q, want %q", got, want)
	}
}
