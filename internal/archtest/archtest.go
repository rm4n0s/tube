// SPDX-License-Identifier: GPL-2.0-only

// Package archtest checks the rules of docs/SPEC.md §4.2 over Tube's source: which package may
// import which, the imports and calls that are forbidden, the module's direct dependencies, and
// that every error Tag is asserted by a test. It reads the Go files with go/parser and never
// builds them, so the files of every platform are checked on any platform.
package archtest

import (
	"bufio"
	"bytes"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagSourceWalkFailed   = "ArchtestSourceWalkFailed"
	TagSourceReadFailed   = "ArchtestSourceReadFailed"
	TagSourceParseFailed  = "ArchtestSourceParseFailed"
	TagGoModUnreadable    = "ArchtestGoModUnreadable"
	TagGoModWithoutModule = "ArchtestGoModWithoutModule"
)

// The folders of the macOS helper (rules 5 and 12): the proof of step 8.1, which the user runs
// once with sudo and which is built only with the tag tube_mac_proof, may start any program.
const (
	helperDir = "internal/core/helper/"
	proofDir  = "internal/core/helper/proof/"
)

// helperPrograms are the only programs that internal/core/helper starts, by these paths (rule 5,
// docs/SPEC.md §19.3).
var helperPrograms = []string{"/sbin/pfctl", "/sbin/ifconfig", "/usr/bin/dscl", "/bin/launchctl"}

// The import paths the rules name.
const (
	errorsModule = "github.com/rm4n0s/errors"
	vpnModule    = "github.com/rm4n0s/gopenvpn-conn"
	// glutterModule draws the windows of gtube (rule 13).
	glutterModule = "github.com/rm4n0s/glutter"
)

// allowedDependencies are the modules go.mod may require directly (CLAUDE.md "Go conventions").
var allowedDependencies = []string{
	vpnModule,
	errorsModule,
	"golang.org/x/sys",
	"charm.land/bubbletea/v2",
	"charm.land/lipgloss/v2",
	// What Bubble Tea and Lip Gloss bring in, which the terminal UI uses for cell widths and for
	// cutting text that holds styles (CLAUDE.md: "and what these bring in").
	"github.com/charmbracelet/x/ansi",
	glutterModule,
}

// charmPrefixes are the import path prefixes of Bubble Tea, Lip Gloss and the rest of Charm.
var charmPrefixes = []string{"charm.land/", "github.com/charmbracelet/"}

// sourceDirs are the folders of the module that hold Tube's Go code.
var sourceDirs = []string{"assets", "cmd", "internal"}

// spdxLine is the first line of every Go file (rule 6).
const spdxLine = "// SPDX-License-Identifier: GPL-2.0-only"

// Violation is one place where the source breaks a rule of docs/SPEC.md §4.2.
type Violation struct {
	// Rule is the number of the rule in docs/SPEC.md §4.2.
	Rule int
	// File is the file's path from the module root, with slashes ("go.mod" for rule 9).
	File string
	// Line is the line in File.
	Line int
	// Message says what is wrong.
	Message string
}

// String formats the violation as "file:line: rule N: message".
func (v Violation) String() string {
	return v.File + ":" + strconv.Itoa(v.Line) + ": rule " + strconv.Itoa(v.Rule) + ": " + v.Message
}

// sourceFile is one parsed Go file of the module.
type sourceFile struct {
	// rel is the path from the module root, with slashes.
	rel string
	// test says whether it is a _test.go file.
	test bool
	// data is the file's content.
	data []byte
	fset *token.FileSet
	ast  *ast.File
}

// line returns the line of a position in the file.
func (f *sourceFile) line(pos token.Pos) int {
	return f.fset.Position(pos).Line
}

// importName returns the name under which the file imports path ("" when it does not, "." and
// "_" as written).
func (f *sourceFile) importName(path string) string {
	for _, spec := range f.ast.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil || p != path {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return p[strings.LastIndex(p, "/")+1:]
	}
	return ""
}

// loadSources parses every Go file under the source folders of root, skipping testdata folders.
// The files come sorted by path.
func loadSources(root string) ([]*sourceFile, error) {
	var files []*sourceFile
	fset := token.NewFileSet()
	tree := os.DirFS(root)
	for _, dir := range sourceDirs {
		if _, err := fs.Stat(tree, dir); os.IsNotExist(err) {
			continue
		}
		err := fs.WalkDir(tree, dir, func(rel string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return errors.NewErr(TagSourceWalkFailed, walkErr).SetMetadata("path", rel)
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") {
				return nil
			}
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return errors.NewErr(TagSourceReadFailed, err).SetMetadata("path", rel)
			}
			parsed, err := parser.ParseFile(fset, rel, data, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return errors.NewErr(TagSourceParseFailed, err).SetMetadata("path", rel)
			}
			files = append(files, &sourceFile{rel: rel, test: strings.HasSuffix(rel, "_test.go"), data: data, fset: fset, ast: parsed})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

// goMod is what the rules need of a go.mod file.
type goMod struct {
	// module is the module's path.
	module string
	// direct maps each directly required module to its line.
	direct map[string]int
}

// readGoMod reads the module path and the direct requirements of root's go.mod.
func readGoMod(root string) (*goMod, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, errors.NewErr(TagGoModUnreadable, err).SetMetadata("root", root)
	}
	mod := &goMod{direct: map[string]int{}}
	inRequire := false
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		indirect := strings.Contains(line, "// indirect")
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
		case fields[0] == "module" && len(fields) >= 2:
			mod.module = strings.Trim(fields[1], `"`)
		case fields[0] == "require" && len(fields) == 2 && fields[1] == "(":
			inRequire = true
		case inRequire && fields[0] == ")":
			inRequire = false
		case fields[0] == "require" && len(fields) >= 3:
			if !indirect {
				mod.direct[fields[1]] = n
			}
		case inRequire && len(fields) >= 2:
			if !indirect {
				mod.direct[fields[0]] = n
			}
		}
	}
	if mod.module == "" {
		return nil, errors.New(TagGoModWithoutModule, "go.mod has no module line", "root", root)
	}
	return mod, nil
}

// hasPathPrefix says whether an import path is prefix itself or a package below it.
func hasPathPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// CheckBoundaries checks rules 1 to 6 and 8 to 13 of docs/SPEC.md §4.2 over the module at root
// and returns every place that breaks one, sorted by file and line. Rule 7 is ScanTags.
func CheckBoundaries(root string) ([]Violation, error) {
	mod, err := readGoMod(root)
	if err != nil {
		return nil, err
	}
	files, err := loadSources(root)
	if err != nil {
		return nil, err
	}
	var out []Violation
	for _, f := range files {
		out = append(out, checkImports(f, mod.module)...)
		out = append(out, checkCalls(f)...)
		out = append(out, checkLicense(f)...)
		out = append(out, checkInvisible(f)...)
		out = append(out, checkHelper(f)...)
		out = append(out, checkDesk(f)...)
		out = append(out, checkGtube(f)...)
	}
	for dep, line := range mod.direct {
		allowed := false
		for _, a := range allowedDependencies {
			if dep == a {
				allowed = true
			}
		}
		if !allowed {
			out = append(out, Violation{Rule: 9, File: "go.mod", Line: line, Message: "the dependency " + dep + " is not one CLAUDE.md allows"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Rule < out[j].Rule
	})
	return out, nil
}

// inTestSupport says whether a file is in a package that only tests use: a folder of its path
// has a name that ends with "test" (storagetest, vpntest, nstest, archtest).
func inTestSupport(rel string) bool {
	dirs := strings.Split(rel, "/")
	for _, dir := range dirs[:len(dirs)-1] {
		if strings.HasSuffix(dir, "test") {
			return true
		}
	}
	return false
}

// checkImports checks the imports of one file against rules 1 to 5, 8, 12 and 13.
func checkImports(f *sourceFile, module string) []Violation {
	inCore := strings.HasPrefix(f.rel, "internal/core/")
	inApp := strings.HasPrefix(f.rel, "internal/app/")
	inTUI := strings.HasPrefix(f.rel, "internal/tui/")
	inCmd := strings.HasPrefix(f.rel, "cmd/tube/")
	inVPN := strings.HasPrefix(f.rel, "internal/core/vpn/")
	inProfiles := strings.HasPrefix(f.rel, "internal/core/profiles/")
	inSandbox := strings.HasPrefix(f.rel, "internal/core/sandbox/")
	inHelper := strings.HasPrefix(f.rel, helperDir)
	inGUI := strings.HasPrefix(f.rel, "internal/gui/")
	inGtube := strings.HasPrefix(f.rel, "cmd/gtube/")
	// The desk itself, not the packages below it (desktest).
	inDesk := strings.HasPrefix(f.rel, deskDir) && !strings.Contains(strings.TrimPrefix(f.rel, deskDir), "/")
	inAssets := strings.HasPrefix(f.rel, "assets/")

	var out []Violation
	add := func(rule int, spec *ast.ImportSpec, message string) {
		out = append(out, Violation{Rule: rule, File: f.rel, Line: f.line(spec.Pos()), Message: message})
	}
	for _, spec := range f.ast.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		isApp := hasPathPrefix(path, module+"/internal/app")
		isTUI := hasPathPrefix(path, module+"/internal/tui")
		isCore := hasPathPrefix(path, module+"/internal/core")
		isVPNLib := hasPathPrefix(path, vpnModule)
		isGUI := hasPathPrefix(path, module+"/internal/gui")
		isDesk := hasPathPrefix(path, module+"/internal/desk")
		isGlutter := hasPathPrefix(path, glutterModule)
		isCharm := false
		for _, p := range charmPrefixes {
			if strings.HasPrefix(path, p) {
				isCharm = true
			}
		}
		switch {
		case path == "C":
			add(8, spec, `import "C": Tube is cgo-free`)
		case path == "errors":
			add(4, spec, "the standard library errors package is imported; use "+errorsModule)
		case inAssets && hasPathPrefix(path, module):
			add(13, spec, "assets imports "+path+"; it imports nothing of Tube")
		case inCore && (isApp || isTUI || isCharm || isDesk):
			add(1, spec, "internal/core imports "+path)
		case inGUI && isCore && !hasPathPrefix(path, module+"/internal/core/clock") && !hasPathPrefix(path, module+"/internal/core/sanitize"):
			add(13, spec, "internal/gui imports "+path+"; of the core it may import only clock and sanitize")
		case isGUI && !inGUI && !inGtube:
			add(13, spec, "only cmd/gtube may import "+path)
		case isGlutter && !inGUI && !inGtube:
			add(13, spec, "Glutter may be imported only under internal/gui and cmd/gtube, not "+path+" here")
		case inApp && (isTUI || isCharm):
			add(1, spec, "internal/app imports "+path)
		case inTUI && isCore && !hasPathPrefix(path, module+"/internal/core/clock") && !hasPathPrefix(path, module+"/internal/core/sanitize"):
			add(2, spec, "internal/tui imports "+path+"; of the core it may import only clock and sanitize")
		case isTUI && !inTUI && !inCmd:
			add(2, spec, "only cmd/tube may import "+path)
		case isCharm && !inTUI && !inCmd:
			add(2, spec, "Bubble Tea and Lip Gloss may be imported only under internal/tui and cmd/tube, not "+path+" here")
		case hasPathPrefix(path, vpnModule+"/vpnnet"):
			add(3, spec, "vpnnet of gopenvpn-conn is not used: "+path)
		case isVPNLib && !inVPN && !inProfiles:
			add(3, spec, "only internal/core/vpn and internal/core/profiles may import "+path)
		case path == "os/exec" && !f.test && !inSandbox && !inTUI && !inHelper && !inDesk && !inTestSupport(f.rel):
			add(5, spec, "os/exec may be imported only under internal/core/sandbox, internal/tui, internal/core/helper and internal/desk, and by tests")
		case hasPathPrefix(path, module+"/"+strings.TrimSuffix(helperDir, "/")) && !inCmd && !inHelper:
			add(12, spec, "only cmd/tube may import "+path)
		}
	}
	return out
}

// checkCalls checks the calls and names of one file against rules 4 and 11.
func checkCalls(f *sourceFile) []Violation {
	if f.test {
		return nil
	}
	fmtName := f.importName("fmt")
	var out []Violation
	ast.Inspect(f.ast, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := x.X.(*ast.Ident); ok && fmtName != "" && pkg.Name == fmtName && x.Sel.Name == "Errorf" {
				out = append(out, Violation{Rule: 4, File: f.rel, Line: f.line(x.Pos()), Message: "fmt.Errorf is used; use " + errorsModule})
			}
		case *ast.Ident:
			if x.Name == "InsecureSkipVerify" {
				out = append(out, Violation{Rule: 11, File: f.rel, Line: f.line(x.Pos()), Message: "InsecureSkipVerify outside tests"})
			}
		}
		return true
	})
	return out
}

// checkHelper checks a file of internal/core/helper against rules 5 and 12: it builds only for
// macOS, and (but in a test or the proof) every program it starts is one of helperPrograms,
// written as a string literal in the call to exec.Command or exec.CommandContext.
func checkHelper(f *sourceFile) []Violation {
	if !strings.HasPrefix(f.rel, helperDir) {
		return nil
	}
	var out []Violation
	if !onlyFor(f, "darwin") {
		out = append(out, Violation{Rule: 12, File: f.rel, Line: 1, Message: "a file of internal/core/helper builds only for macOS (_darwin.go or //go:build darwin)"})
	}
	execName := f.importName("os/exec")
	if f.test || strings.HasPrefix(f.rel, proofDir) || execName == "" {
		return out
	}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			if sel, ok := x.Type.(*ast.SelectorExpr); ok && isPkg(sel.X, execName) && sel.Sel.Name == "Cmd" {
				out = append(out, Violation{Rule: 5, File: f.rel, Line: f.line(x.Pos()), Message: "an exec.Cmd is made by hand; internal/core/helper starts programs only with exec.Command or exec.CommandContext"})
			}
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || !isPkg(sel.X, execName) {
				return true
			}
			arg := -1
			switch sel.Sel.Name {
			case "Command":
				arg = 0
			case "CommandContext":
				arg = 1
			}
			if arg < 0 || len(x.Args) <= arg {
				return true
			}
			if program, ok := stringLiteral(x.Args[arg]); !ok || !slices.Contains(helperPrograms, program) {
				out = append(out, Violation{Rule: 5, File: f.rel, Line: f.line(x.Pos()), Message: "internal/core/helper starts only " + strings.Join(helperPrograms, ", ") + ", each written as a string literal"})
			}
		}
		return true
	})
	return out
}

// deskDir is the folder of the desk, which starts no program but the gtube that runs it (rule 5,
// docs/SPEC.md §21.6 "Open").
const deskDir = "internal/desk/"

// deskProgram is the one program that the desk starts: the expression of its own gtube.
const deskProgram = "d.opts.Gtube"

// checkDesk checks a file of internal/desk (not of the packages below it) against rule 5: but in
// a test, every program that it starts is its own gtube, d.opts.Gtube, with exec.Command.
func checkDesk(f *sourceFile) []Violation {
	if !strings.HasPrefix(f.rel, deskDir) || strings.Contains(strings.TrimPrefix(f.rel, deskDir), "/") || f.test {
		return nil
	}
	execName := f.importName("os/exec")
	if execName == "" {
		return nil
	}
	var out []Violation
	bad := func(pos token.Pos) {
		out = append(out, Violation{Rule: 5, File: f.rel, Line: f.line(pos), Message: "internal/desk starts only its own gtube, exec.Command(" + deskProgram + ", ...)"})
	}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit:
			if sel, ok := x.Type.(*ast.SelectorExpr); ok && isPkg(sel.X, execName) && sel.Sel.Name == "Cmd" {
				bad(x.Pos())
			}
		case *ast.SelectorExpr:
			// Any use of the package but exec.Command (exec.CommandContext, exec.LookPath, ...).
			if isPkg(x.X, execName) && x.Sel.Name != "Command" && x.Sel.Name != "Cmd" {
				bad(x.Pos())
			}
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || !isPkg(sel.X, execName) || sel.Sel.Name != "Command" {
				return true
			}
			if len(x.Args) == 0 || types.ExprString(x.Args[0]) != deskProgram {
				bad(x.Pos())
			}
		}
		return true
	})
	return out
}

// gtubeDirs are the folders of gtube, which is for Linux only (rule 13, docs/SPEC.md D42).
var gtubeDirs = []string{"cmd/gtube/", "internal/gui/"}

// checkGtube checks a file of gtube against rule 13: it builds only for Linux, so that a build
// and the tests on macOS leave gtube out.
func checkGtube(f *sourceFile) []Violation {
	for _, dir := range gtubeDirs {
		if strings.HasPrefix(f.rel, dir) && !onlyFor(f, "linux") {
			return []Violation{{Rule: 13, File: f.rel, Line: 1, Message: "a file of gtube builds only for Linux (_linux.go or //go:build linux)"}}
		}
	}
	return nil
}

// isPkg says whether an expression is the name under which a file imports a package.
func isPkg(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == name
}

// stringLiteral returns the value of an expression that is a string literal.
func stringLiteral(x ast.Expr) (string, bool) {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil
}

// onlyFor says whether a file builds only for one system (darwin, linux): its name ends with
// _<goos>.go or _<goos>_test.go (with an architecture or not), or its //go:build line is false
// whenever that system is.
func onlyFor(f *sourceFile, goos string) bool {
	name := strings.TrimSuffix(strings.TrimSuffix(f.rel[strings.LastIndex(f.rel, "/")+1:], ".go"), "_test")
	parts := strings.Split(name, "_")
	for i := len(parts) - 1; i >= 1 && i >= len(parts)-2; i-- {
		if parts[i] == goos {
			return true
		}
	}
	for _, group := range f.ast.Comments {
		if group.Pos() >= f.ast.Package {
			break
		}
		for _, c := range group.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			expr, err := constraint.Parse(c.Text)
			if err != nil {
				return false
			}
			return !buildsWithout(expr, goos)
		}
	}
	return false
}

// buildsWithout says whether some choice of the expression's tags, with the system's tag false,
// makes it true.
func buildsWithout(expr constraint.Expr, goos string) bool {
	tags := exprTags(expr, goos, nil)
	for set := 0; set < 1<<len(tags); set++ {
		if expr.Eval(func(tag string) bool {
			i := slices.Index(tags, tag)
			return i >= 0 && set&(1<<i) != 0
		}) {
			return true
		}
	}
	return false
}

// exprTags adds the tags of a build expression, but the system's, to tags.
func exprTags(expr constraint.Expr, goos string, tags []string) []string {
	switch x := expr.(type) {
	case *constraint.TagExpr:
		if x.Tag != goos && !slices.Contains(tags, x.Tag) {
			tags = append(tags, x.Tag)
		}
	case *constraint.NotExpr:
		tags = exprTags(x.X, goos, tags)
	case *constraint.AndExpr:
		tags = exprTags(x.Y, goos, exprTags(x.X, goos, tags))
	case *constraint.OrExpr:
		tags = exprTags(x.Y, goos, exprTags(x.X, goos, tags))
	}
	return tags
}

// checkLicense checks one file against rule 6: its first line is the SPDX line.
func checkLicense(f *sourceFile) []Violation {
	first, _, _ := bytes.Cut(f.data, []byte("\n"))
	if string(first) == spdxLine {
		return nil
	}
	return []Violation{{Rule: 6, File: f.rel, Line: 1, Message: "the first line is not " + spdxLine}}
}

// checkInvisible checks one file against rule 10: no control or format character but the newline
// and the tab, and no invalid UTF-8. Such a character is written as an escape, so that the code
// a reviewer sees is the code the compiler gets. It reports a line once.
func checkInvisible(f *sourceFile) []Violation {
	var out []Violation
	line := 1
	reported := 0
	for i := 0; i < len(f.data); {
		r, size := utf8.DecodeRune(f.data[i:])
		i += size
		switch {
		case r == '\n':
			line++
		case r == '\t':
		case (r == utf8.RuneError && size == 1) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) ||
			unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r):
			if reported != line {
				reported = line
				out = append(out, Violation{Rule: 10, File: f.rel, Line: line,
					Message: "an invisible character (U+" + strings.ToUpper(strconv.FormatInt(int64(r), 16)) + "); write it as an escape"})
			}
		}
	}
	return out
}
