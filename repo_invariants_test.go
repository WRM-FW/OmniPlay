package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type mygoConfig struct {
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Out              string   `json:"out"`
	ResourcesExclude []string `json:"resourcesExclude"`
}

// TestReleaseConfigInvariants enforces the OmniPlay identity and that no
// update feed (the original project's or any other) is configured: OmniPlay
// updates manually from its own releases.
func TestReleaseConfigInvariants(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg mygoConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Name != "OmniPlay" || cfg.Identifier != "dev.wrmfw.omniplay" || cfg.Version != "0.1.7" {
		t.Errorf("mygo.json identity = %+v, want OmniPlay/dev.wrmfw.omniplay/0.1.7", cfg)
	}
	if cfg.Out != "build.noindex" {
		t.Errorf("mygo.json out = %q, want %q", cfg.Out, "build.noindex")
	}
	for _, banned := range []string{"updates", "macos", "mydouyin.pages.dev"} {
		if strings.Contains(string(raw), banned) {
			t.Errorf("mygo.json must not contain %q", banned)
		}
	}
	if _, err := os.Stat(filepath.Join("scripts", "build-windows.ps1")); err != nil {
		t.Errorf("Windows build script missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(".github", "workflows", "windows.yml")); err != nil {
		t.Errorf("Windows workflow missing: %v", err)
	}
}

// TestNoBundledFFmpegBinaries ensures Windows playback stays on native Media
// Foundation with no FFmpeg executables or DLLs checked into the repo.
func TestNoBundledFFmpegBinaries(t *testing.T) {
	forbidden := regexp.MustCompile(`^(ffmpeg|ffprobe)(\.exe)?$|^(avcodec|avformat|avutil|avfilter|swresample|swscale).*\.dll$`)
	skipDirs := map[string]bool{
		".git":          true,
		"build.noindex": true,
		".gradle":       true,
		".wrangler":     true,
		"build":         true,
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if forbidden.MatchString(strings.ToLower(d.Name())) {
			t.Errorf("forbidden bundled FFmpeg binary/DLL in repo: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

// TestTestsIsolateTempAndCacheDirs checks that Go tests and shell scripts do
// not leak files into ~/Library/Caches or leave uncleaned os.MkdirTemp dirs.
func TestTestsIsolateTempAndCacheDirs(t *testing.T) {
	fset := token.NewFileSet()
	skipDirs := map[string]bool{
		".git":          true,
		"build.noindex": true,
		"tv":            true,
		".wrangler":     true,
		".artideck":     true,
		".alma":         true,
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") || filepath.Clean(path) == "repo_invariants_test.go" {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		fileIsolatesHome := astHasEnvIsolation(file)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			fnName := fn.Name.Name
			isTestMain := fnName == "TestMain"
			hasRemoveAll := astCallsSelector(fn.Body, "os", "RemoveAll")
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BasicLit:
					if x.Kind == token.STRING && strings.Contains(x.Value, "Library/Caches") {
						pos := fset.Position(x.Pos())
						t.Errorf("%s:%d: test must not write or reference ~/Library/Caches directly; use t.TempDir()", pos.Filename, pos.Line)
					}
				case *ast.CallExpr:
					sel, ok := x.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					pkg, ok := sel.X.(*ast.Ident)
					if !ok || pkg.Name != "os" {
						return true
					}
					pos := fset.Position(x.Pos())
					switch sel.Sel.Name {
					case "MkdirTemp":
						if !isTestMain || !hasRemoveAll {
							t.Errorf("%s:%d: use t.TempDir() instead of os.MkdirTemp in %s", pos.Filename, pos.Line, fnName)
						}
					case "UserCacheDir":
						if !fileIsolatesHome && !astHasEnvIsolation(fn.Body) {
							t.Errorf("%s:%d: os.UserCacheDir() in test without HOME/XDG_CACHE_HOME isolation", pos.Filename, pos.Line)
						}
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk Go tests: %v", err)
	}

	scripts, err := filepath.Glob(filepath.Join("scripts", "*.sh"))
	if err != nil {
		t.Fatalf("glob scripts: %v", err)
	}
	for _, s := range scripts {
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatalf("read %s: %v", s, err)
		}
		if strings.Contains(string(b), "Library/Caches") {
			t.Errorf("%s references Library/Caches; use $TMPDIR instead", s)
		}
	}
}

func astCallsSelector(root ast.Node, pkg, fn string) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && id.Name == pkg && sel.Sel.Name == fn {
			found = true
			return false
		}
		return true
	})
	return found
}

func astHasEnvIsolation(root ast.Node) bool {
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "Setenv") {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if ok && lit.Kind == token.STRING {
			v := strings.Trim(lit.Value, `"`)
			if v == "HOME" || v == "XDG_CACHE_HOME" || v == "LOCALAPPDATA" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}






func extractWorkflowScript(t *testing.T, yamlText string) string {
	t.Helper()
	lines := strings.Split(yamlText, "\n")
	start := -1
	scriptIndent := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "script: |" {
			start = i + 1
			scriptIndent = len(line) - len(strings.TrimLeft(line, " "))
			break
		}
	}
	if start < 0 {
		t.Fatal("could not locate `script: |` in issue-triage.yml")
	}
	var out []string
	bodyIndent := -1
	for _, line := range lines[start:] {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent <= scriptIndent {
			break
		}
		if bodyIndent < 0 {
			bodyIndent = indent
		}
		if len(line) >= bodyIndent {
			out = append(out, line[bodyIndent:])
		} else {
			out = append(out, strings.TrimLeft(line, " "))
		}
	}
	return strings.Join(out, "\n")
}

func TestNoCommittedAgentSkillTooling(t *testing.T) {
	forbiddenPaths := []string{
		"skills-lock.json",
		filepath.Join(".agents", "skills"),
		filepath.Join(".claude", "skills"),
		filepath.Join(".cursor", "rules"),
	}
	for _, p := range forbiddenPaths {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("forbidden local agent tooling artifact in repo: %s", p)
		}
	}
}

// The app embeds its icons (internal/app/logo.go) and mygo reads the app
// icon straight from resources/icon.png, so none of resources/ ships: on
// Windows and Linux it would land next to the executable (#264).
func TestDesignIconsExcludedFromAppResources(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg mygoConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("resources")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || slices.ContainsFunc(cfg.ResourcesExclude, func(p string) bool {
			ok, _ := path.Match(p, e.Name())
			return ok
		}) {
			continue
		}
		t.Errorf("resources/%s would ship next to MyDouyin.exe: exclude it in mygo.json, or change this test if the app reads it at run time", e.Name())
	}
}

// TestWebViewsAreMadeInOnePlace: a window's first web view leaves the frame
// before it under the later ones on Windows, which newWebView drops (#1457).
func TestWebViewsAreMadeInOnePlace(t *testing.T) {
	files, err := filepath.Glob("internal/app/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if filepath.Base(f) == "webview_under.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), ".NewWebView(") {
			t.Errorf("%s makes a web view itself; use newWebView", f)
		}
	}
}
