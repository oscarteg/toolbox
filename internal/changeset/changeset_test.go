package changeset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarteg/toolbox/internal/conventional"
)

func TestRenderGroupsAndBump(t *testing.T) {
	commits := []conventional.Commit{
		conventional.Parse("feat(api): add login"),
		conventional.Parse("fix: correct rounding"),
		conventional.Parse("chore: bump deps"),
		conventional.Parse("just noise"), // skipped
	}
	out, err := Render([]string{"@scope/a", "@scope/b"}, commits)
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}

	want := "---\n'@scope/a': minor\n'@scope/b': minor\n---\n\n" +
		"## New Features\n\n- feat(api): add login\n\n" +
		"## Bug Fixes\n\n- fix: correct rounding\n\n" +
		"## Other Changes\n\n- chore: bump deps\n"
	if out != want {
		t.Errorf("Render mismatch.\n got:\n%q\nwant:\n%q", out, want)
	}
}

func TestRenderMajorBump(t *testing.T) {
	out, err := Render([]string{"pkg"}, []conventional.Commit{conventional.Parse("feat!: drop v1")})
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	if !strings.Contains(out, "'pkg': major") {
		t.Errorf("expected major bump, got:\n%s", out)
	}
}

func TestRenderNoReleaseWorthyCommits(t *testing.T) {
	_, err := Render([]string{"pkg"}, []conventional.Commit{conventional.Parse("random text")})
	if err == nil {
		t.Fatal("expected error for no release-worthy commits")
	}
}

func TestDirDetection(t *testing.T) {
	root := t.TempDir()
	if _, ok := Dir(root); ok {
		t.Error("Dir should report false when .changeset is absent")
	}
	if err := os.Mkdir(filepath.Join(root, DirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := Dir(root); !ok {
		t.Error("Dir should report true when .changeset exists")
	}
}

func TestLoadConfigDefaultsAndOverride(t *testing.T) {
	root := t.TempDir()
	if got := LoadConfig(root).BaseBranch; got != "main" {
		t.Errorf("default BaseBranch = %q, want main", got)
	}

	csDir := filepath.Join(root, DirName)
	if err := os.MkdirAll(csDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(csDir, "config.json"), []byte(`{"baseBranch":"develop"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadConfig(root).BaseBranch; got != "develop" {
		t.Errorf("BaseBranch = %q, want develop", got)
	}
}

func TestDiscoverPackages(t *testing.T) {
	root := t.TempDir()
	mkPkg(t, filepath.Join(root, "packages", "a"), `{"name":"@scope/a"}`)
	mkPkg(t, filepath.Join(root, "packages", "b"), `{"name":"@scope/b"}`)
	mkPkg(t, filepath.Join(root, "node_modules", "junk"), `{"name":"junk"}`) // skipped
	mkPkg(t, root, `{"name":"root-pkg"}`)                                    // root included

	pkgs, err := DiscoverPackages(root)
	if err != nil {
		t.Fatalf("DiscoverPackages error: %v", err)
	}
	got := make([]string, len(pkgs))
	for i, p := range pkgs {
		got[i] = p.Name
	}
	want := []string{"@scope/a", "@scope/b", "root-pkg"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("packages = %v, want %v", got, want)
	}
}

func TestRankByChangedFiles(t *testing.T) {
	pkgs := []Package{
		{Name: "@scope/a", RelPath: "packages/a"},
		{Name: "@scope/b", RelPath: "packages/b"},
		{Name: "@scope/c", RelPath: "packages/c"},
		{Name: "root", RelPath: "."},
	}
	changed := []string{"packages/b/src/index.ts", "README.md"}

	ranked := RankByChangedFiles(pkgs, changed)

	if ranked[0].Name != "@scope/b" || !ranked[0].Touched {
		t.Errorf("expected touched @scope/b first, got %+v", ranked[0])
	}
	for _, p := range ranked {
		if p.Name == "root" && p.Touched {
			t.Error("root package should never be marked touched")
		}
		if p.Name == "@scope/a" && p.Touched {
			t.Error("@scope/a has no changed files, should not be touched")
		}
	}
}

func mkPkg(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}
