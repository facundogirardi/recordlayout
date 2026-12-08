// Package natural extrae diseños de registro de programas y data areas (LDA/PDA/GDA) de Natural (Software AG).
package natural

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/facundogirardi/recordlayout/layout"
)

// Resolver devuelve el texto de una data area por nombre (para LOCAL/PARAMETER/GLOBAL USING).
type Resolver func(name string) (text string, ok bool)

// Parse analiza un programa Natural (con DEFINE DATA) o el fuente de una data area.
func Parse(src string, resolve Resolver) *layout.Result {
	p := &parser{res: &layout.Result{Language: "natural"}, resolve: resolve}
	p.parse(src, "LOCAL", 0)
	for _, r := range p.res.Records {
		p.finalize(r.Root)
		p.res.Warnings = append(p.res.Warnings, r.Compute()...)
	}
	return p.res
}

type parser struct {
	res     *layout.Result
	resolve Resolver
	label   string // nombre de la data area en proceso, para los mensajes
}

type scope struct {
	section string
	stack   []*layout.Field
	vars    *layout.Record // variables sueltas de nivel 1
}

var (
	entryRe  = regexp.MustCompile(`^(\d{1,2})\s+(\S+)\s*(.*)$`)
	formatRe = regexp.MustCompile(`(?i)^([AUNPIFBLDTC])\s*(\d+)?(?:[.,](\d+))?\s*(?:/(.*))?$`)
	// dimensiones: "10", "1:10", "1:5,1:3" o variables ("1:#N", "1:V", "*")
	dimsRe    = regexp.MustCompile(`^\s*(?:\d+|\*|[\w#*+\-]+\s*:\s*[\w#*+\-]+)\s*(?:,\s*(?:\d+|\*|[\w#*+\-]+\s*:\s*[\w#*+\-]+)\s*)*$`)
	viewRe    = regexp.MustCompile(`(?i)^VIEW\s+(?:OF\s+)?(\S+)`)
	listingRe = regexp.MustCompile(`(?i)^(\d{1,2})\s+([#&A-Z0-9][\w#@$&\-]*)\s+([AUNPIFBLDTC])\s*(\d+(?:[.,]\d+)?)?\s*(.*)$`)
	usingRe   = regexp.MustCompile(`(?i)^(LOCAL|PARAMETER|GLOBAL)\s+USING\s+(\S+)`)
	scopeRe   = regexp.MustCompile(`(?i)^(LOCAL|PARAMETER|GLOBAL|INDEPENDENT|CONTEXT|OBJECT)\b\s*(.*)$`)
)

// clean quita comentarios (* en columna 1, ** y /*) y bloques INIT/CONST <...> que pueden ocupar varias líneas.
func clean(src string) []struct {
	text string
	line int
} {
	var out []struct {
		text string
		line int
	}
	depth := 0
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(raw, "*") || strings.HasPrefix(strings.TrimSpace(raw), "**") {
			continue
		}
		var b strings.Builder
		var quote rune
		rs := []rune(raw)
		for j := 0; j < len(rs); j++ {
			c := rs[j]
			switch {
			case quote != 0:
				if c == quote {
					quote = 0
				}
				if depth == 0 {
					b.WriteRune(c)
				}
				continue
			case c == '\'' || c == '"':
				quote = c
			case c == '/' && j+1 < len(rs) && rs[j+1] == '*':
				j = len(rs)
				continue
			case c == '<':
				depth++
				continue
			case c == '>' && depth > 0:
				depth--
				continue
			}
			if depth == 0 {
				b.WriteRune(c)
			}
		}
		if t := strings.TrimSpace(b.String()); t != "" {
			out = append(out, struct {
				text string
				line int
			}{t, i + 1})
		}
	}
	return out
}

func (p *parser) warn(line int, format string, args ...any) {
	prefix := fmt.Sprintf("línea %d: ", line)
	if p.label != "" {
		prefix = fmt.Sprintf("%s, línea %d: ", p.label, line)
	}
	p.res.Warnings = append(p.res.Warnings, prefix+fmt.Sprintf(format, args...))
}

func (p *parser) parse(src, defaultSection string, depth int) {
	sc := &scope{section: defaultSection}
	for _, l := range clean(src) {
		text := l.text
		up := strings.ToUpper(text)
		if strings.HasPrefix(up, "DEFINE DATA") {
			text = strings.TrimSpace(text[len("DEFINE DATA"):])
			up = strings.ToUpper(text)
			if text == "" {
				continue
			}
		}
		if strings.HasPrefix(up, "END-DEFINE") {
			return
		}
		if m := usingRe.FindStringSubmatch(text); m != nil {
			p.using(strings.ToUpper(m[1]), strings.ToUpper(m[2]), l.line, depth)
			sc = &scope{section: strings.ToUpper(m[1])}
			continue
		}
		if m := scopeRe.FindStringSubmatch(text); m != nil && !entryRe.MatchString(text) {
			if depth == 0 {
				sc = &scope{section: strings.ToUpper(m[1])}
			}
			if strings.TrimSpace(m[2]) == "" {
				continue
			}
			text = strings.TrimSpace(m[2])
		}
		if entryRe.MatchString(text) {
			p.entry(sc, text, l.line)
		}
	}
}

func (p *parser) using(kind, name string, line, depth int) {
	imp := layout.Import{Name: name, Kind: kind + " USING", Line: line}
	var text string
	var ok bool
	if p.resolve != nil && depth < 10 {
		text, ok = p.resolve(name)
	}
	imp.Resolved = ok
	p.res.Imports = append(p.res.Imports, imp)
	if ok {
		prev := p.label
		p.label = name
		p.parse(text, kind+" USING "+name, depth+1)
		p.label = prev
	}
}

func (p *parser) entry(sc *scope, text string, line int) {
	m := entryRe.FindStringSubmatch(text)
	level, _ := strconv.Atoi(m[1])
	name, rest := m[2], strings.TrimSpace(m[3])
	f := &layout.Field{Level: level, Line: line, Name: strings.ToUpper(name)}

	switch {
	case strings.EqualFold(name, "REDEFINE"):
		target := strings.ToUpper(strings.Fields(rest + " ?")[0])
		f.Name = "REDEFINE " + target
		f.Redefines = target
		f.Type = layout.TypeGroup
	case viewRe.MatchString(rest):
		f.Type = layout.TypeView
		f.Note = "vista del DDM " + strings.ToUpper(viewRe.FindStringSubmatch(rest)[1])
	case strings.HasPrefix(rest, "("):
		end := strings.IndexByte(rest, ')')
		if end < 0 {
			p.warn(line, "%s: falta el paréntesis de cierre", f.Name)
			return
		}
		inner := strings.TrimSpace(rest[1:end])
		after := strings.ToUpper(rest[end+1:])
		if fm := formatRe.FindStringSubmatch(inner); fm != nil {
			p.elementary(f, fm, strings.Contains(after, "DYNAMIC"), line)
		} else if dimsRe.MatchString(strings.ToUpper(inner)) {
			f.Type = layout.TypeGroup
			f.Occurs = p.dims(inner, f.Name, line)
		} else {
			p.warn(line, "%s: formato %q no reconocido", f.Name, inner)
			f.Type = layout.TypeUnknown
		}
	default:
		// formato de listado del editor de data areas: "2 #NUMERO   N 10"
		if lm := listingRe.FindStringSubmatch(text); lm != nil {
			fm := []string{"", lm[3], "", "", ""}
			if lm[4] != "" {
				parts := strings.FieldsFunc(lm[4], func(r rune) bool { return r == '.' || r == ',' })
				fm[2] = parts[0]
				if len(parts) > 1 {
					fm[3] = parts[1]
				}
			}
			if idx := strings.Trim(strings.TrimSpace(lm[5]), "()"); idx != "" && dimsRe.MatchString(strings.ToUpper(idx)) && strings.Contains(idx, ":") {
				fm[4] = idx
			}
			p.elementary(f, fm, false, line)
		} else {
			f.Type = layout.TypeGroup
		}
	}
	p.attach(sc, f, line)
}

// elementary completa tipo y tamaño a partir del formato Natural.
func (p *parser) elementary(f *layout.Field, fm []string, dynamic bool, line int) {
	letter := strings.ToUpper(fm[1])
	n, _ := strconv.Atoi(fm[2])
	dec, _ := strconv.Atoi(fm[3])
	f.Format = letter
	if fm[2] != "" {
		f.Format += fm[2]
		if fm[3] != "" {
			f.Format += "." + fm[3]
		}
	}
	if fm[4] != "" {
		f.Format += "/" + strings.TrimSpace(fm[4])
		f.Occurs = p.dims(fm[4], f.Name, line)
	}
	need := func(ok bool, msg string) {
		if !ok {
			p.warn(line, "%s (%s): %s", f.Name, f.Format, msg)
		}
	}
	switch letter {
	case "A":
		f.Type, f.Size = layout.TypeAlphanumeric, n
		if dynamic || n == 0 {
			f.Note = "DYNAMIC: longitud variable"
			f.Size = 0
		}
	case "U":
		f.Type, f.Size = layout.TypeUnicode, n*2
	case "N":
		f.Type, f.Size, f.Digits, f.Decimals = layout.TypeZoned, n+dec, n+dec, dec
		need(n+dec > 0 && n+dec <= 29, "N admite de 1 a 29 dígitos")
	case "P":
		f.Type, f.Size, f.Digits, f.Decimals = layout.TypePacked, (n+dec)/2+1, n+dec, dec
		need(n+dec > 0 && n+dec <= 29, "P admite de 1 a 29 dígitos")
	case "I":
		f.Type, f.Size = layout.TypeInteger, n
		need(n == 1 || n == 2 || n == 4, "I debe ser 1, 2 o 4")
	case "F":
		f.Type, f.Size = layout.TypeFloat, n
		need(n == 4 || n == 8, "F debe ser 4 u 8")
	case "B":
		f.Type, f.Size = layout.TypeBinary, n
	case "L":
		f.Type, f.Size = layout.TypeLogical, 1
	case "D":
		f.Type, f.Size, f.Note = layout.TypeDate, 4, "almacenada como P6"
	case "T":
		f.Type, f.Size, f.Note = layout.TypeTime, 7, "almacenada como P12"
	case "C":
		f.Type, f.Size = layout.TypeControl, 2
	}
	f.Signed = letter == "N" || letter == "P" || letter == "I" || letter == "F"
}

// dims calcula la cantidad de ocurrencias de "1:10", "10", "1:5,1:3" o "*".
func (p *parser) dims(spec, name string, line int) int {
	total := 1
	for _, d := range strings.Split(spec, ",") {
		d = strings.TrimSpace(d)
		lo, hi, found := strings.Cut(d, ":")
		if !found {
			lo, hi = "1", d
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil || b < a {
			p.warn(line, "%s: dimensión %q variable o no numérica; se toma 1 ocurrencia", name, d)
			continue
		}
		total *= b - a + 1
	}
	return total
}

func (p *parser) attach(sc *scope, f *layout.Field, line int) {
	if f.Level == 1 {
		if f.IsGroup() {
			root := &layout.Field{Level: 0, Type: layout.TypeGroup, Children: []*layout.Field{f}}
			name := f.Name
			if f.Redefines != "" {
				f.Note = "redefine " + f.Redefines + " (nivel 1)"
				f.Redefines = ""
			}
			p.res.Records = append(p.res.Records, &layout.Record{Name: name, Section: sc.section, Root: root})
			sc.stack = []*layout.Field{root, f}
			return
		}
		// variable suelta de nivel 1
		if sc.vars == nil {
			sc.vars = &layout.Record{
				Name:    "VARIABLES " + sc.section,
				Section: sc.section,
				Root:    &layout.Field{Level: 0, Type: layout.TypeGroup},
			}
			p.res.Records = append(p.res.Records, sc.vars)
		}
		sc.vars.Root.Children = append(sc.vars.Root.Children, f)
		sc.stack = nil
		return
	}
	for len(sc.stack) > 1 && sc.stack[len(sc.stack)-1].Level >= f.Level {
		sc.stack = sc.stack[:len(sc.stack)-1]
	}
	if len(sc.stack) == 0 {
		p.warn(line, "%s (nivel %d) no tiene un grupo de nivel 1 que lo contenga", f.Name, f.Level)
		return
	}
	parent := sc.stack[len(sc.stack)-1]
	if parent.Type == layout.TypeView && f.Type == layout.TypeGroup && f.Format == "" {
		// campo de una vista sin formato explícito: el formato está en el DDM
		f.Type = layout.TypeUnknown
		f.Note = "formato definido en el DDM"
	}
	if parent.Type == layout.TypeUnknown {
		parent.Type = layout.TypeGroup // grupo periódico / múltiple de una vista
		parent.Note = ""
	}
	if !parent.IsGroup() {
		p.warn(line, "%s queda debajo de %s, que no es un grupo", f.Name, parent.Name)
		return
	}
	parent.Children = append(parent.Children, f)
	sc.stack = append(sc.stack, f)
}

func (p *parser) finalize(f *layout.Field) {
	for _, c := range f.Children {
		if c.Type == layout.TypeGroup && len(c.Children) == 0 {
			c.Type = layout.TypeUnknown
			p.res.Warnings = append(p.res.Warnings, fmt.Sprintf("línea %d: %s no tiene formato ni campos hijos", c.Line, c.Name))
		}
		p.finalize(c)
	}
}
