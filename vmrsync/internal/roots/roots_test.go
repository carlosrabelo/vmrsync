package roots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
}

func writeConfig(t *testing.T, home, content string) {
	t.Helper()
	dir := filepath.Join(home, ".config", "vmrsync")
	mustMkdir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "roots.json"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestResolve_numericAndPaths(t *testing.T) {
	home := setupHome(t)
	for _, name := range []string{"Sources", "Sources1", "Sources2", "Outro"} {
		mustMkdir(t, filepath.Join(home, name))
	}

	tests := map[string]string{
		"0":          "Sources",
		"1":          "Sources1",
		"2":          "Sources2",
		"10":         "Sources10",
		"Sources1":   "Sources1",
		"Outro":      "Outro",
		"~/Sources2": "Sources2",
	}
	for spec, want := range tests {
		sel, err := Resolve(spec)
		if err != nil {
			t.Errorf("Resolve(%q): %v", spec, err)
			continue
		}
		if sel.Local != filepath.Join(home, want) {
			t.Errorf("Resolve(%q).Local = %q, want %q", spec, sel.Local, filepath.Join(home, want))
		}
	}

	for _, bad := range []string{"", "does-not-exist", "s1"} {
		if _, err := Resolve(bad); err == nil {
			t.Errorf("Resolve(%q) should fail", bad)
		}
	}
	if _, err := Resolve("does-not-exist"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown root error = %v", err)
	}
}

func TestResolve_configPresetsAndRemote(t *testing.T) {
	home := setupHome(t)
	writeConfig(t, home, `{
  "1": {"local": "~/OtherOne"},
  "work": {"local": "~/Docs", "remote": "/vmrsync/custom"}
}`)
	mustMkdir(t, filepath.Join(home, "Sources1"))
	mustMkdir(t, filepath.Join(home, "OtherOne"))

	sel, err := Resolve("1")
	if err != nil {
		t.Fatal(err)
	}
	if sel.Local != filepath.Join(home, "OtherOne") {
		t.Errorf("config preset should win over numeric alias: %+v", sel)
	}

	sel, err = Resolve("work")
	if err != nil {
		t.Fatal(err)
	}
	if sel.Local != filepath.Join(home, "Docs") || sel.Remote != "/vmrsync/custom" {
		t.Errorf("work = %+v", sel)
	}
}

func TestResolve_invalidConfig(t *testing.T) {
	home := setupHome(t)
	writeConfig(t, home, `{bad json`)
	if _, err := Resolve("1"); err == nil || !strings.Contains(err.Error(), "roots config") {
		t.Fatalf("want config error, got %v", err)
	}

	writeConfig(t, home, `{"s1": {"remote": "/vmrsync/x"}}`)
	if _, err := Resolve("s1"); err == nil || !strings.Contains(err.Error(), "missing local") {
		t.Fatalf("want missing local error, got %v", err)
	}
}

func TestConfigPath_fallbackHomeConfig(t *testing.T) {
	home := setupHome(t)
	t.Setenv("XDG_CONFIG_HOME", "")
	data := `{"perso": {"local": "~/Personal"}}`
	dir := filepath.Join(home, ".config", "vmrsync")
	mustMkdir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "roots.json"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	sel, err := Resolve("perso")
	if err != nil {
		t.Fatal(err)
	}
	if sel.Local != filepath.Join(home, "Personal") {
		t.Errorf("Local = %q", sel.Local)
	}
}
