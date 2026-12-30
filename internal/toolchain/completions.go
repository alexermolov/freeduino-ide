package toolchain

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// CompletionSymbol is a single code-completion entry extracted from a header.
// File and Line locate the definition (for go-to-definition); Params holds the
// comma-separated parameter list of functions/methods (for signature help).
type CompletionSymbol struct {
	Label  string   `json:"label"`
	Kind   string   `json:"kind"`
	Detail string   `json:"detail,omitempty"`
	Params []string `json:"params,omitempty"`
	File   string   `json:"file,omitempty"`
	Line   int      `json:"line,omitempty"`
}

// CompletionIndex holds symbols scanned from installed libraries and cores.
// Symbols are top-level identifiers, Members maps a class name to its
// (including inherited) members, and Instances maps global object names to
// their class type so `obj.` completion can be resolved.
type CompletionIndex struct {
	Symbols   []CompletionSymbol            `json:"symbols"`
	Members   map[string][]CompletionSymbol `json:"members"`
	Instances map[string]string             `json:"instances"`
	// Headers holds the base file names of headers from installed libraries
	// and cores, used to complete `#include` directives.
	Headers []string `json:"headers"`
}

const (
	maxScanFiles   = 5000
	maxHeaderBytes = 1 << 20 // 1 MiB per header
)

// InvalidateCompletions drops the cached completion index.
func (m *Manager) InvalidateCompletions() {
	m.compMu.Lock()
	m.compCache = nil
	m.compMu.Unlock()
}

// CompletionIndex returns (and caches) the completion index built from the
// currently installed libraries and cores.
func (m *Manager) CompletionIndex() CompletionIndex {
	m.compMu.Lock()
	if m.compCache != nil {
		idx := *m.compCache
		m.compMu.Unlock()
		return idx
	}
	m.compMu.Unlock()

	idx := m.buildCompletionIndex()

	m.compMu.Lock()
	m.compCache = &idx
	m.compMu.Unlock()
	return idx
}

func (m *Manager) buildCompletionIndex() CompletionIndex {
	b := &completionBuilder{
		members:   map[string][]CompletionSymbol{},
		parents:   map[string][]string{},
		instances: map[string]string{},
	}
	headerSet := map[string]bool{}
	for _, f := range m.headerFiles() {
		if name := filepath.Base(f); name != "" {
			headerSet[name] = true
		}
		data, err := os.ReadFile(f)
		if err != nil || len(data) == 0 {
			continue
		}
		if len(data) > maxHeaderBytes {
			data = data[:maxHeaderBytes]
		}
		parseHeader(string(data), f, b)
	}
	idx := b.finish()
	headers := make([]string, 0, len(headerSet))
	for name := range headerSet {
		headers = append(headers, name)
	}
	sort.Strings(headers)
	idx.Headers = headers
	return idx
}

// externalRoots are the directories a source file may be opened from for
// go-to-definition.
func (m *Manager) externalRoots() []string {
	return []string{
		filepath.Join(m.userDir, "libraries"),
		filepath.Join(m.dataDir, "libraries"),
		filepath.Join(m.dataDir, "packages"),
	}
}

// ResolveExternalFile validates that path lies within the installed libraries
// or cores directories and returns its cleaned absolute path.
func (m *Manager) ResolveExternalFile(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for _, root := range m.externalRoots() {
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if abs == absRoot || strings.HasPrefix(abs, absRoot+string(os.PathSeparator)) {
			return abs, nil
		}
	}
	return "", errors.New("file is outside the libraries directory")
}

// headerFiles collects header paths from installed libraries and platform
// cores/variants, skipping example and documentation folders.
func (m *Manager) headerFiles() []string {
	roots := []string{
		filepath.Join(m.userDir, "libraries"),
		filepath.Join(m.dataDir, "libraries"),
	}
	globs := []string{
		filepath.Join(m.dataDir, "packages", "*", "hardware", "*", "*", "cores"),
		filepath.Join(m.dataDir, "packages", "*", "hardware", "*", "*", "libraries"),
		filepath.Join(m.dataDir, "packages", "*", "hardware", "*", "*", "variants"),
	}
	for _, g := range globs {
		if matches, _ := filepath.Glob(g); len(matches) > 0 {
			roots = append(roots, matches...)
		}
	}

	var out []string
	seen := map[string]bool{}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if len(out) >= maxScanFiles {
				return fs.SkipAll
			}
			if d.IsDir() {
				switch strings.ToLower(d.Name()) {
				case "examples", "example", "extras", "docs":
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if (ext == ".h" || ext == ".hpp" || ext == ".hh") && !seen[path] {
				seen[path] = true
				out = append(out, path)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// Header parsing
// ---------------------------------------------------------------------------

type completionBuilder struct {
	symbols   []CompletionSymbol
	members   map[string][]CompletionSymbol
	parents   map[string][]string
	instances map[string]string
}

func (b *completionBuilder) addSymbol(s CompletionSymbol) {
	if s.Label == "" {
		return
	}
	b.symbols = append(b.symbols, s)
}

func (b *completionBuilder) addMember(cls string, s CompletionSymbol) {
	if cls == "" || s.Label == "" {
		return
	}
	b.members[cls] = append(b.members[cls], s)
}

type decl struct {
	header     string
	body       string
	hasBody    bool
	offset     int // start of header within the parsed text
	bodyOffset int // start of body content within the parsed text
}

type parseCtx struct {
	file    string
	lineIdx *lineIndex
	b       *completionBuilder
}

func (c *parseCtx) lineOf(d decl, baseOffset int) int {
	return c.lineIdx.line(baseOffset + d.offset + leadingSpace(d.header))
}

var (
	defineRe    = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+([A-Za-z_]\w*)([^\n]*)`)
	accessRe    = regexp.MustCompile(`\b(?:public|protected|private|signals|slots)\s*:`)
	classHeadRe = regexp.MustCompile(`\b(?:class|struct)\s+([A-Za-z_]\w*)\b`)
	namespaceRe = regexp.MustCompile(`\bnamespace\s+([A-Za-z_]\w*)\b`)
	enumHeadRe  = regexp.MustCompile(`\benum\b`)
	// forwardDeclRe matches bodyless declarations such as `class Foo;`,
	// `enum class Color : uint8_t;` or `namespace ns;`. These are skipped so
	// the real definition indexed later is not shadowed by a stub.
	forwardDeclRe = regexp.MustCompile(`^(?:class|struct|union|enum(?:\s+(?:class|struct))?|namespace)\s+[A-Za-z_]\w*\s*(?::[^{}();]*)?$`)
)

func parseHeader(src, file string, b *completionBuilder) {
	clean := stripComments(src)
	li := newLineIndex(clean)
	ctx := &parseCtx{file: file, lineIdx: li, b: b}

	// Object-like #define constants.
	for _, loc := range defineRe.FindAllStringSubmatchIndex(clean, -1) {
		name := clean[loc[2]:loc[3]]
		rest := clean[loc[4]:loc[5]]
		if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "(") {
			continue // function-like macro
		}
		if isIncludeGuard(name) {
			continue
		}
		sym := CompletionSymbol{
			Label:  name,
			Kind:   "constant",
			Detail: strings.TrimSpace(rest),
			File:   file,
			Line:   li.line(loc[0]),
		}
		b.addSymbol(sym)
	}

	// Blank remaining preprocessor lines (same length -> offsets unchanged).
	clean = blankPreprocessor(clean)
	parseScope(ctx, clean, 0, false, "", 0)
}

func parseScope(ctx *parseCtx, text string, baseOffset int, inClass bool, clsName string, depth int) {
	if depth > 8 {
		return
	}
	// Blank access specifiers, preserving offsets and length.
	text = accessRe.ReplaceAllStringFunc(text, func(m string) string {
		return strings.Repeat(" ", len(m))
	})
	for _, d := range splitDecls(text) {
		if strings.TrimSpace(d.header) == "" {
			continue
		}
		parseDecl(ctx, d, baseOffset, inClass, clsName, depth)
	}
}

func parseDecl(ctx *parseCtx, d decl, baseOffset int, inClass bool, clsName string, depth int) {
	header := stripTemplatePrefix(strings.TrimSpace(d.header))
	trimmed := stripLeadingSpecifiers(header)
	line := ctx.lineOf(d, baseOffset)

	// A friend declaration does not define a member of the enclosing class.
	if !d.hasBody && strings.HasPrefix(trimmed, "friend ") {
		return
	}
	// Skip forward declarations so the actual definition wins.
	if !d.hasBody && !strings.ContainsAny(header, "()=") && forwardDeclRe.MatchString(trimmed) {
		return
	}

	// namespace Name { ... }
	if d.hasBody && namespaceRe.MatchString(header) && !strings.Contains(header, "(") {
		parseScope(ctx, d.body, baseOffset+d.bodyOffset, inClass, clsName, depth+1)
		return
	}

	// enum [class] Name [ : base ] { ... }
	if d.hasBody && enumHeadRe.MatchString(header) && !strings.Contains(header, "(") {
		parseEnum(ctx, header, d, baseOffset, line, inClass, clsName)
		return
	}

	// class / struct definition
	if d.hasBody && !strings.Contains(header, "(") && !strings.Contains(header, "=") {
		if cm := classHeadRe.FindAllStringSubmatch(header, -1); len(cm) > 0 {
			name := cm[len(cm)-1][1]
			sym := CompletionSymbol{Label: name, Kind: "class", File: ctx.file, Line: line}
			if inClass {
				ctx.b.addMember(clsName, sym)
			} else {
				ctx.b.addSymbol(sym)
			}
			if bases := parseBases(header, name); len(bases) > 0 {
				ctx.b.parents[name] = append(ctx.b.parents[name], bases...)
			}
			parseScope(ctx, d.body, baseOffset+d.bodyOffset, true, name, depth+1)
			return
		}
	}

	// extern "C" { ... } block
	if d.hasBody && strings.Contains(header, `"`) && !strings.Contains(header, "(") && !strings.Contains(header, "=") {
		parseScope(ctx, d.body, baseOffset+d.bodyOffset, inClass, clsName, depth+1)
		return
	}

	// function / method (a '=' before the '(' means an initializer, not a
	// function declaration, e.g. `int x = analogRead(A0);`)
	if pIdx := strings.IndexByte(header, '('); pIdx >= 0 && !strings.Contains(header[:pIdx], "=") {
		addFunction(ctx, header, pIdx, line, inClass, clsName)
		return
	}

	// typedef / using type alias
	if strings.HasPrefix(trimmed, "typedef ") || strings.HasPrefix(trimmed, "using ") {
		addTypeAlias(ctx, trimmed, line, inClass, clsName)
		return
	}

	// variable / field / extern instance
	if name, typ, ok := parseVariable(header); ok {
		sym := CompletionSymbol{Label: name, Kind: "variable", Detail: typ, File: ctx.file, Line: line}
		if inClass {
			sym.Kind = "field"
			ctx.b.addMember(clsName, sym)
			return
		}
		ctx.b.addSymbol(sym)
		if strings.HasPrefix(strings.TrimSpace(header), "extern") && typ != "" {
			if tn, _ := lastIdentifier(typ); tn != "" && !isReservedWord(tn) {
				ctx.b.instances[name] = tn
			}
		}
	}
}

func parseEnum(ctx *parseCtx, header string, d decl, baseOffset, line int, inClass bool, clsName string) {
	h := header
	if idx := strings.Index(h, "enum"); idx >= 0 {
		h = h[idx+len("enum"):]
	}
	h = strings.TrimSpace(h)
	scoped := false
	for _, kw := range []string{"class", "struct"} {
		if strings.HasPrefix(h, kw) && (len(h) == len(kw) || !isIdentPart(h[len(kw)])) {
			h = strings.TrimSpace(h[len(kw):])
			scoped = true
			break
		}
	}
	if c := singleColon(h); c >= 0 {
		h = h[:c]
	}
	enumName, _ := lastIdentifier(h)
	if enumName != "" && !isReservedWord(enumName) {
		sym := CompletionSymbol{Label: enumName, Kind: "type", File: ctx.file, Line: line}
		if inClass {
			ctx.b.addMember(clsName, sym)
		} else {
			ctx.b.addSymbol(sym)
		}
	} else {
		enumName = ""
	}
	if !d.hasBody {
		return
	}
	depth := 0
	start := 0
	body := d.body
	addItem := func(seg string, segOffset int) {
		lead := leadingSpace(seg)
		raw := strings.TrimSpace(seg)
		if eq := strings.IndexByte(raw, '='); eq >= 0 {
			raw = strings.TrimSpace(raw[:eq])
		}
		if !isIdentifier(raw) || isReservedWord(raw) {
			return
		}
		sym := CompletionSymbol{
			Label: raw,
			Kind:  "constant",
			File:  ctx.file,
			Line:  ctx.lineIdx.line(baseOffset + d.bodyOffset + segOffset + lead),
		}
		// Enumerators are addressable as `EnumName::ITEM` for both scoped and
		// unscoped enums, so expose them as members of the enum type.
		if enumName != "" {
			ctx.b.addMember(enumName, sym)
		}
		if scoped {
			// Scoped enums do not leak their enumerators into the enclosing scope.
			return
		}
		if inClass {
			ctx.b.addMember(clsName, sym)
		} else {
			ctx.b.addSymbol(sym)
		}
	}
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				addItem(body[start:i], start)
				start = i + 1
			}
		}
	}
	addItem(body[start:], start)
}

func addFunction(ctx *parseCtx, header string, pIdx, line int, inClass bool, clsName string) {
	i := pIdx - 1
	for i >= 0 && isSpaceByte(header[i]) {
		i--
	}
	if i < 0 {
		return
	}
	end := i + 1
	for i >= 0 && isIdentPart(header[i]) {
		i--
	}
	name := header[i+1 : end]
	if name == "" || name == "operator" || isReservedWord(name) {
		return
	}
	if i >= 0 && header[i] == '~' {
		return // destructor
	}
	paramsRaw, _ := parenParams(header, pIdx)
	retType := stripLeadingSpecifiers(strings.TrimSpace(header[:i+1]))
	detail := strings.TrimSpace(retType + " " + name + "(" + strings.TrimSpace(paramsRaw) + ")")
	sym := CompletionSymbol{
		Label:  name,
		Kind:   "function",
		Detail: detail,
		Params: splitParams(paramsRaw),
		File:   ctx.file,
		Line:   line,
	}
	if inClass {
		sym.Kind = "method"
		ctx.b.addMember(clsName, sym)
		return
	}
	ctx.b.addSymbol(sym)
}

func addTypeAlias(ctx *parseCtx, header string, line int, inClass bool, clsName string) {
	var name, detail string
	if strings.HasPrefix(header, "typedef ") {
		h := strings.TrimSpace(strings.TrimPrefix(header, "typedef "))
		if strings.Contains(h, "(") {
			return
		}
		name, _ = lastIdentifier(h)
		detail = strings.TrimSpace(h)
	} else if strings.HasPrefix(header, "using ") {
		h := strings.TrimSpace(strings.TrimPrefix(header, "using "))
		eq := strings.IndexByte(h, '=')
		if eq < 0 {
			return
		}
		name = strings.TrimSpace(h[:eq])
		detail = strings.TrimSpace(h[eq+1:])
	}
	if !isIdentifier(name) || isReservedWord(name) {
		return
	}
	sym := CompletionSymbol{Label: name, Kind: "type", Detail: detail, File: ctx.file, Line: line}
	if inClass {
		ctx.b.addMember(clsName, sym)
		return
	}
	ctx.b.addSymbol(sym)
}

func parseVariable(header string) (name, typ string, ok bool) {
	h := strings.TrimSpace(header)
	if h == "" {
		return
	}
	if eq := strings.IndexByte(h, '='); eq >= 0 {
		h = h[:eq]
	}
	if br := strings.IndexByte(h, '['); br >= 0 {
		h = h[:br]
	}
	if c := singleColon(h); c >= 0 {
		h = h[:c]
	}
	name, rest := lastIdentifier(h)
	if name == "" || isReservedWord(name) || !isIdentifier(name) {
		return "", "", false
	}
	return name, rest, true
}

func parseBases(header, className string) []string {
	idx := strings.LastIndex(header, className)
	if idx < 0 {
		return nil
	}
	rest := header[idx+len(className):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return nil
	}
	list := rest[colon+1:]
	var bases []string
	for _, part := range strings.Split(list, ",") {
		for _, f := range strings.Fields(part) {
			lower := strings.ToLower(f)
			if lower == "public" || lower == "protected" || lower == "private" || lower == "virtual" {
				continue
			}
			if lt := strings.IndexByte(f, '<'); lt >= 0 {
				f = f[:lt]
			}
			if isIdentifier(f) && !isReservedWord(f) {
				bases = append(bases, f)
			}
			break
		}
	}
	return bases
}

// splitParams splits a raw parameter list on top-level commas.
func splitParams(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "void" {
		return nil
	}
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(raw[start:i]))
				start = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(raw[start:]); rest != "" {
		parts = append(parts, rest)
	}
	return parts
}

func (b *completionBuilder) finish() CompletionIndex {
	b.symbols = dedupeSymbols(b.symbols)

	resolved := make(map[string][]CompletionSymbol, len(b.members))
	var visit func(name string, stack map[string]bool) []CompletionSymbol
	visit = func(name string, stack map[string]bool) []CompletionSymbol {
		if m, ok := resolved[name]; ok {
			return m
		}
		if stack[name] {
			return nil
		}
		stack[name] = true
		out := append([]CompletionSymbol{}, b.members[name]...)
		for _, p := range b.parents[name] {
			out = append(out, visit(p, stack)...)
		}
		delete(stack, name)
		out = dedupeSymbols(out)
		resolved[name] = out
		return out
	}
	for name := range b.members {
		visit(name, map[string]bool{})
	}
	for name := range b.parents {
		visit(name, map[string]bool{})
	}

	return CompletionIndex{
		Symbols:   b.symbols,
		Members:   resolved,
		Instances: b.instances,
	}
}

func dedupeSymbols(in []CompletionSymbol) []CompletionSymbol {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]int, len(in))
	out := make([]CompletionSymbol, 0, len(in))
	for _, s := range in {
		if s.Label == "" {
			continue
		}
		key := s.Label
		if s.Kind == "function" || s.Kind == "method" {
			// Keep overloads: overloaded functions share a label but differ in
			// parameters and are all needed for signature help. Identical
			// signatures still merge below.
			key = s.Label + "\x00" + strings.Join(s.Params, ",")
		}
		if i, ok := seen[key]; ok {
			if out[i].Detail == "" && s.Detail != "" {
				out[i].Detail = s.Detail
			}
			if out[i].File == "" && s.File != "" {
				out[i].File = s.File
				out[i].Line = s.Line
			}
			if len(out[i].Params) == 0 && len(s.Params) > 0 {
				out[i].Params = s.Params
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, s)
	}
	return out
}

// ---------------------------------------------------------------------------
// Low-level helpers
// ---------------------------------------------------------------------------

type lineIndex struct {
	starts []int
}

func newLineIndex(s string) *lineIndex {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return &lineIndex{starts: starts}
}

// line returns the 1-based line number for a byte offset.
func (li *lineIndex) line(offset int) int {
	idx := sort.Search(len(li.starts), func(i int) bool { return li.starts[i] > offset }) - 1
	if idx < 0 {
		return 1
	}
	return idx + 1
}

// blankPreprocessor replaces preprocessor directive lines with spaces while
// preserving byte offsets and newlines.
func blankPreprocessor(src string) string {
	out := []byte(src)
	i, n := 0, len(out)
	for i < n {
		j := i
		for j < n && (out[j] == ' ' || out[j] == '\t') {
			j++
		}
		if j < n && out[j] == '#' {
			for j < n && out[j] != '\n' {
				out[j] = ' '
				j++
			}
		}
		for i < n && out[i] != '\n' {
			i++
		}
		if i < n {
			i++
		}
	}
	return string(out)
}

// splitDecls splits a scope into declarations delimited by ';' or a balanced
// brace block, capturing the block body and recoding byte offsets.
func splitDecls(text string) []decl {
	var out []decl
	start := 0
	i := 0
	for i < len(text) {
		switch text[i] {
		case '{':
			header := text[start:i]
			depth := 1
			j := i + 1
			for j < len(text) && depth > 0 {
				if text[j] == '{' {
					depth++
				} else if text[j] == '}' {
					depth--
				}
				j++
			}
			body := ""
			if j-1 > i+1 {
				body = text[i+1 : j-1]
			}
			out = append(out, decl{header: header, body: body, hasBody: true, offset: start, bodyOffset: i + 1})
			i = j
			start = j
			for i < len(text) && isSpaceByte(text[i]) {
				i++
			}
			if i < len(text) && text[i] == ';' {
				i++
				start = i
			}
			continue
		case ';':
			out = append(out, decl{header: text[start:i], offset: start})
			i++
			start = i
			continue
		}
		i++
	}
	if strings.TrimSpace(text[start:]) != "" {
		out = append(out, decl{header: text[start:], offset: start})
	}
	return out
}

// stripComments removes // and /* */ comments while keeping string literals
// and preserving newlines so line numbers stay aligned with the source file.
func stripComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	i, n := 0, len(src)
	for i < n {
		switch {
		case src[i] == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
		case src[i] == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i+1 < n {
				i += 2
			}
		case src[i] == '"' || src[i] == '\'':
			q := src[i]
			b.WriteByte(src[i])
			i++
			for i < n {
				c := src[i]
				b.WriteByte(c)
				i++
				if c == '\\' && i < n {
					b.WriteByte(src[i])
					i++
					continue
				}
				if c == q {
					break
				}
			}
		default:
			b.WriteByte(src[i])
			i++
		}
	}
	return b.String()
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func leadingSpace(s string) int {
	i := 0
	for i < len(s) && isSpaceByte(s[i]) {
		i++
	}
	return i
}

func isIdentPart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func isIdentifier(s string) bool {
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}

// lastIdentifier returns the trailing identifier and the text preceding it.
func lastIdentifier(s string) (name, rest string) {
	s = strings.TrimSpace(s)
	end := len(s)
	for end > 0 && !isIdentPart(s[end-1]) {
		end--
	}
	if end == 0 {
		return "", ""
	}
	start := end
	for start > 0 && isIdentPart(s[start-1]) {
		start--
	}
	if s[start] >= '0' && s[start] <= '9' {
		return "", ""
	}
	return s[start:end], strings.TrimSpace(s[:start])
}

// parenParams returns the text between the '(' at open and its matching ')'.
func parenParams(s string, open int) (string, int) {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[open+1 : i], i
			}
		}
	}
	return s[open+1:], len(s) - 1
}

// singleColon finds a ':' that is not part of a '::' scope operator.
func singleColon(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ':' {
			continue
		}
		if i+1 < len(s) && s[i+1] == ':' {
			i++
			continue
		}
		if i > 0 && s[i-1] == ':' {
			continue
		}
		return i
	}
	return -1
}

// stripTemplatePrefix removes a leading `template<...>` clause, returning the
// declaration that follows it. The angle-bracket list is balanced so nested
// template arguments are handled.
func stripTemplatePrefix(s string) string {
	if !strings.HasPrefix(s, "template") {
		return s
	}
	if len(s) > len("template") && isIdentPart(s[len("template")]) {
		return s
	}
	rest := strings.TrimSpace(s[len("template"):])
	if !strings.HasPrefix(rest, "<") {
		return s
	}
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '<':
			depth++
		case '>':
			depth--
			if depth == 0 {
				return strings.TrimSpace(rest[i+1:])
			}
		}
	}
	return s
}

func stripLeadingSpecifiers(s string) string {
	for {
		s = strings.TrimSpace(s)
		changed := false
		for _, kw := range []string{"static", "virtual", "inline", "explicit", "constexpr", "friend", "mutable", "register"} {
			if strings.HasPrefix(s, kw) && len(s) > len(kw) && !isIdentPart(s[len(kw)]) {
				s = s[len(kw):]
				changed = true
				break
			}
		}
		if !changed {
			return s
		}
	}
}

func isIncludeGuard(name string) bool {
	up := strings.ToUpper(name)
	for _, suf := range []string{"_H", "_H_", "_HPP", "_HPP_", "_INCLUDED", "_INCLUDED_"} {
		if strings.HasSuffix(up, suf) {
			return true
		}
	}
	return false
}

var reservedWords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true, "return": true, "switch": true,
	"case": true, "break": true, "continue": true, "do": true, "default": true,
	"template": true, "public": true, "private": true, "protected": true, "class": true,
	"struct": true, "enum": true, "union": true, "namespace": true, "using": true,
	"typedef": true, "extern": true, "sizeof": true, "operator": true, "new": true,
	"delete": true, "this": true, "true": true, "false": true, "nullptr": true,
	"const": true, "static": true, "virtual": true, "inline": true, "friend": true,
	"goto": true, "try": true, "catch": true, "throw": true,
}

func isReservedWord(s string) bool {
	return reservedWords[s]
}
