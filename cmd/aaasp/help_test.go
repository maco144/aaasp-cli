package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// dispatched reads the package source and returns every command the code
// handles, as "cmd" or "cmd sub" (first name of each case; later names are
// aliases), plus the synopses from "usage: aaasp ..." messages.
func dispatched(t *testing.T) (cmds []string, usages []string) {
	t.Helper()
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	funcs := map[string]*ast.FuncDecl{}
	usageRe := regexp.MustCompile(`usage: aaasp ([^\n]+)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				funcs[n.Name.Name] = n
			case *ast.BasicLit:
				if s, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING {
					for _, m := range usageRe.FindAllStringSubmatch(s, -1) {
						usages = append(usages, m[1])
					}
				}
			}
			return true
		})
	}

	// cases returns, for the first switch on tag in fn, each case's first
	// string and the cmd* functions its body calls.
	cases := func(fn *ast.FuncDecl, tag string) map[string][]string {
		out := map[string][]string{}
		var sw *ast.SwitchStmt
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if s, ok := n.(*ast.SwitchStmt); ok && sw == nil {
				if id, ok := s.Tag.(*ast.Ident); ok && id.Name == tag {
					sw = s
				}
			}
			return sw == nil
		})
		if sw == nil {
			return nil
		}
		for _, st := range sw.Body.List {
			cc := st.(*ast.CaseClause)
			if len(cc.List) == 0 {
				continue // default
			}
			lit, ok := cc.List[0].(*ast.BasicLit)
			if !ok {
				t.Fatalf("%s: case on %s is not a string literal", fn.Name.Name, tag)
			}
			name, _ := strconv.Unquote(lit.Value)
			out[name] = nil
			for _, s := range cc.Body {
				ast.Inspect(s, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok {
						if id, ok := c.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, "cmd") {
							out[name] = append(out[name], id.Name)
						}
					}
					return true
				})
			}
		}
		return out
	}

	top := cases(funcs["main"], "cmd")
	if len(top) == 0 {
		t.Fatal("no command switch found in main")
	}
	for name, called := range top {
		var subs map[string][]string
		for _, fn := range called {
			d := funcs[fn]
			if d == nil {
				t.Fatalf("%q calls %s, which is not in this package", name, fn)
			}
			subs = cases(d, "sub")
		}
		if len(subs) == 0 {
			cmds = append(cmds, name)
		}
		for sub := range subs {
			cmds = append(cmds, name+" "+sub)
		}
	}
	sort.Strings(cmds)
	return cmds, usages
}

// documented returns the synopsis of each command line in the Commands
// section of a help text: the part before the description.
func documented(text string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "Commands:"):
			in = true
			continue
		case in && line != "" && !strings.HasPrefix(line, " "):
			return out
		}
		if !in || !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		syn, _, _ := strings.Cut(strings.TrimSpace(line), "  ")
		out = append(out, syn)
	}
	return out
}

// command strips arguments and flags from a synopsis: "runs show <id>" -> "runs show".
func command(syn string) string {
	var words []string
	for _, w := range strings.Fields(syn) {
		if strings.ContainsAny(w[:1], "<[-") {
			break
		}
		words = append(words, w)
	}
	return strings.Join(words, " ")
}

func checkHelp(t *testing.T, where, text string) {
	t.Helper()
	cmds, usages := dispatched(t)
	syns := documented(text)
	if len(syns) == 0 {
		t.Fatalf("%s: no Commands section found", where)
	}
	listed := map[string]bool{}
	synSet := map[string]bool{}
	for _, s := range syns {
		listed[command(s)] = true
		synSet[s] = true
	}
	handled := map[string]bool{}
	for _, c := range cmds {
		handled[c] = true
		if !listed[c] {
			t.Errorf("%s: %q is handled but not listed", where, c)
		}
	}
	for _, s := range syns {
		if !handled[command(s)] {
			t.Errorf("%s: %q is listed but not handled", where, s)
		}
	}
	for _, u := range usages {
		if !synSet[u] {
			t.Errorf("%s: usage %q does not match its line", where, u)
		}
	}
}

func TestHelpMatchesCommands(t *testing.T) {
	checkHelp(t, "--help", helpText)
}

func TestREADMEMatchesCommands(t *testing.T) {
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	checkHelp(t, "README", string(b))
}

// TestJSONAlonePrintsHelp runs the binary: main calls os.Exit.
func TestJSONAlonePrintsHelp(t *testing.T) {
	bin := buildCLI(t)
	out, err := exec.Command(bin, "--json").CombinedOutput()
	if err != nil {
		t.Fatalf("aaasp --json: %v\n%s", err, out)
	}
	if string(out) != helpText {
		t.Errorf("aaasp --json printed:\n%s", out)
	}
}

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

// buildCLI builds the binary once for tests that need main, which calls os.Exit.
func buildCLI(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "aaasp-test")
		if err != nil {
			buildErr = err
			return
		}
		builtBin = filepath.Join(dir, "aaasp")
		if out, err := exec.Command("go", "build", "-o", builtBin, ".").CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func TestMain(m *testing.M) {
	code := m.Run()
	if builtBin != "" {
		os.RemoveAll(filepath.Dir(builtBin))
	}
	os.Exit(code)
}
