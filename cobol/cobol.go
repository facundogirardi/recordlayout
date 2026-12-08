// Package cobol extrae diseños de registro de copybooks y programas COBOL.
package cobol

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/facundogirardi/recordlayout/layout"
)

// Resolver devuelve el texto de un copybook por nombre (para COPY). ok=false si no está disponible.
type Resolver func(name string) (text string, ok bool)

// Parse analiza un copybook o un programa COBOL completo.
// En un programa solo se procesa la DATA DIVISION; las sentencias COPY se resuelven con resolve (puede ser nil).
func Parse(src string, resolve Resolver) *layout.Result {
	b := &builder{res: &layout.Result{Language: "cobol"}, resolve: resolve, section: "COPYBOOK"}
	b.process(statements(src), 0, "")
	for _, r := range b.res.Records {
		finalize(r.Root, b)
		b.res.Warnings = append(b.res.Warnings, r.Compute()...)
	}
	return b.res
}

type statement struct {
	text string
	line int
}

type srcLine struct {
	text string
	line int
}

// isFixedFormat decide si el fuente usa el formato de columnas tradicional (secuencia en 1-6, indicador en 7).
func isFixedFormat(lines []string) bool {
	fixed, total := 0, 0
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		total++
		if len(l) >= 7 && strings.IndexFunc(l[:6], func(r rune) bool { return r != ' ' && (r < '0' || r > '9') }) < 0 &&
			strings.ContainsRune(" *-/Dd", rune(l[6])) {
			fixed++
		}
	}
	return total > 0 && fixed*2 >= total
}

// normalize quita columnas de secuencia, comentarios y une continuaciones.
func normalize(src string) []srcLine {
	raw := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	fixed := isFixedFormat(raw)
	var out []srcLine
	for i, l := range raw {
		l = strings.TrimRight(strings.ReplaceAll(l, "\t", "    "), " \r")
		var area string
		if fixed {
			if len(l) < 7 {
				continue
			}
			ind := l[6]
			if ind == '*' || ind == '/' {
				continue
			}
			end := len(l)
			if end > 72 {
				end = 72
			}
			area = l[7:end]
			if ind == '-' && len(out) > 0 {
				prev := &out[len(out)-1]
				cont := strings.TrimLeft(area, " ")
				if strings.HasPrefix(cont, "'") || strings.HasPrefix(cont, "\"") {
					cont = cont[1:]
					prev.text = strings.TrimRight(prev.text, " ")
				}
				prev.text += cont
				continue
			}
		} else {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "*") {
				continue
			}
			area = l
		}
		if j := strings.Index(area, "*>"); j >= 0 {
			area = area[:j]
		}
		out = append(out, srcLine{text: area, line: i + 1})
	}
	return out
}

// statements separa el fuente en sentencias terminadas en punto (fuera de literales).
func statements(src string) []statement {
	var (
		out   []statement
		buf   strings.Builder
		start int
		quote byte
	)
	flush := func() {
		if t := strings.TrimSpace(buf.String()); t != "" {
			out = append(out, statement{text: t, line: start})
		}
		buf.Reset()
		start = 0
	}
	for _, l := range normalize(src) {
		for i := 0; i < len(l.text); i++ {
			c := l.text[i]
			if start == 0 && c != ' ' {
				start = l.line
			}
			switch {
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '\'' || c == '"':
				quote = c
			case c == '.' && (i+1 == len(l.text) || l.text[i+1] == ' '):
				flush()
				continue
			}
			buf.WriteByte(c)
		}
		buf.WriteByte(' ')
	}
	flush()
	return out
}

// tokens separa por blancos respetando literales.
func tokens(s string) []string {
	var (
		out   []string
		cur   strings.Builder
		quote byte
	)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
			cur.WriteByte(c)
		case c == ' ' || c == ',' && cur.Len() == 0:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

var levelRe = regexp.MustCompile(`^\d{1,2}$`)

var clauseWords = map[string]bool{
	"PIC": true, "PICTURE": true, "USAGE": true, "OCCURS": true, "REDEFINES": true, "VALUE": true, "VALUES": true,
	"SIGN": true, "LEADING": true, "TRAILING": true, "SEPARATE": true, "SYNC": true, "SYNCHRONIZED": true,
	"JUST": true, "JUSTIFIED": true, "BLANK": true, "INDEXED": true, "GLOBAL": true, "EXTERNAL": true,
	"RENAMES": true, "IS": true,
}

type builder struct {
	res      *layout.Result
	resolve  Resolver
	section  string
	stack    []*layout.Field
	record   *layout.Record
	stopped  bool
	sawData  bool
	copyName string
}

func (b *builder) warn(line int, format string, args ...any) {
	prefix := fmt.Sprintf("línea %d: ", line)
	if b.copyName != "" {
		prefix = fmt.Sprintf("%s, línea %d: ", b.copyName, line)
	}
	b.res.Warnings = append(b.res.Warnings, prefix+fmt.Sprintf(format, args...))
}

func (b *builder) process(stmts []statement, depth int, copyName string) {
	prevCopy := b.copyName
	b.copyName = copyName
	defer func() { b.copyName = prevCopy }()

	for _, st := range stmts {
		if b.stopped {
			return
		}
		toks := tokens(st.text)
		if len(toks) == 0 {
			continue
		}
		up := strings.ToUpper(strings.Join(toks, " "))
		switch {
		case strings.HasPrefix(up, "PROCEDURE DIVISION"):
			b.stopped = true
			return
		case strings.HasPrefix(up, "DATA DIVISION"):
			b.sawData = true
		case strings.HasSuffix(up, " SECTION") && len(toks) == 2:
			b.section = strings.ToUpper(toks[0])
			b.record, b.stack = nil, nil
		case strings.EqualFold(toks[0], "FD") || strings.EqualFold(toks[0], "SD"):
			if len(toks) > 1 {
				b.section = "FD " + strings.ToUpper(toks[1])
				b.record, b.stack = nil, nil
			}
		case strings.EqualFold(toks[0], "COPY") && len(toks) > 1:
			b.copy(toks, st.line, depth)
		case levelRe.MatchString(toks[0]):
			b.entry(toks, st.line)
		}
	}
}

func (b *builder) copy(toks []string, line, depth int) {
	name := strings.Trim(toks[1], `'"`)
	imp := layout.Import{Name: strings.ToUpper(name), Kind: "COPY", Line: line}
	var text string
	var ok bool
	if b.resolve != nil && depth < 10 {
		text, ok = b.resolve(name)
	}
	imp.Resolved = ok
	b.res.Imports = append(b.res.Imports, imp)
	if !ok {
		return
	}
	text = applyReplacing(text, toks)
	saveSection := b.section
	b.section = strings.TrimSpace(saveSection + " (COPY " + imp.Name + ")")
	b.process(statements(text), depth+1, "COPY "+imp.Name)
	b.section = saveSection
}

// applyReplacing implementa COPY ... REPLACING ==a== BY ==b== / palabra BY palabra.
func applyReplacing(text string, toks []string) string {
	i := 0
	for i < len(toks) && !strings.EqualFold(toks[i], "REPLACING") {
		i++
	}
	for i++; i+2 < len(toks); i += 3 {
		from, by, to := toks[i], toks[i+1], toks[i+2]
		if !strings.EqualFold(by, "BY") {
			break
		}
		from, to = strings.Trim(from, "="), strings.Trim(to, "=")
		if from == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(from))
		text = re.ReplaceAllLiteralString(text, to)
	}
	return text
}

func (b *builder) entry(toks []string, line int) {
	level, _ := strconv.Atoi(toks[0])
	switch {
	case level == 88:
		return // nombres de condición: no ocupan lugar
	case level == 66:
		b.warn(line, "nivel 66 (RENAMES) no soportado; se ignora")
		return
	case level < 1 || (level > 49 && level != 77):
		b.warn(line, "nivel %02d inválido", level)
		return
	}

	top := level == 1 || level == 77
	if !top {
		if b.record == nil {
			// copybook que empieza en un nivel mayor a 01: se arma un registro implícito
			b.newRecord(nil)
		}
		// cerrar los grupos del mismo nivel o inferiores: en la pila quedan solo los ancestros
		for len(b.stack) > 1 && b.stack[len(b.stack)-1].Level >= level {
			b.stack = b.stack[:len(b.stack)-1]
		}
	}

	f := &layout.Field{Level: level, Line: line, Name: "FILLER"}
	i := 1
	if i < len(toks) && !clauseWords[strings.ToUpper(toks[i])] && normalizeUsage(toks[i]) == "" {
		f.Name = strings.ToUpper(toks[i])
		i++
	}
	var pic, usage string
	var signSeparate, depending bool
	for ; i < len(toks); i++ {
		t := strings.ToUpper(toks[i])
		next := func() string {
			i++
			for i < len(toks) && strings.EqualFold(toks[i], "IS") {
				i++
			}
			if i < len(toks) {
				return toks[i]
			}
			return ""
		}
		switch {
		case t == "PIC" || t == "PICTURE":
			pic = strings.ToUpper(next())
		case t == "USAGE":
			usage = normalizeUsage(next())
		case normalizeUsage(t) != "":
			usage = normalizeUsage(t)
		case t == "REDEFINES":
			f.Redefines = strings.ToUpper(next())
		case t == "OCCURS":
			n, _ := strconv.Atoi(next())
			if i+2 < len(toks) && strings.EqualFold(toks[i+1], "TO") {
				n, _ = strconv.Atoi(toks[i+2])
				i += 2
			}
			f.Occurs = n
		case t == "DEPENDING":
			depending = true
		case t == "SEPARATE":
			signSeparate = true
		case t == "VALUE" || t == "VALUES":
			next() // el literal
		}
	}
	if depending {
		f.Note = "OCCURS DEPENDING ON: se usa el máximo"
	}
	f.Format = pic
	if usage == "" && !top {
		usage = b.inheritedUsage()
	}
	if usage != "" && usage != "DISPLAY" {
		f.Usage = usage
	}

	isElementary := pic != "" || usage == "COMP-1" || usage == "COMP-2" || usage == "INDEX" || usage == "POINTER"
	if isElementary {
		if err := elementSize(f, pic, usage, signSeparate); err != nil {
			b.warn(line, "%v", err)
			f.Type = layout.TypeUnknown
		}
	} else {
		f.Type = layout.TypeGroup
		if usage != "" {
			f.Usage = usage // se hereda a los hijos
		}
	}

	if top {
		b.newRecord(f)
		return
	}
	parent := b.stack[len(b.stack)-1]
	if !parent.IsGroup() {
		b.warn(line, "%s queda debajo de %s, que no es un grupo", f.Name, parent.Name)
		return
	}
	parent.Children = append(parent.Children, f)
	b.stack = append(b.stack, f)
}

func (b *builder) inheritedUsage() string {
	for i := len(b.stack) - 1; i >= 0; i-- {
		if u := b.stack[i].Usage; u != "" && b.stack[i].IsGroup() {
			return u
		}
	}
	return ""
}

func (b *builder) newRecord(top *layout.Field) {
	root := &layout.Field{Level: 0, Type: layout.TypeGroup}
	rec := &layout.Record{Root: root, Section: b.section}
	if top == nil {
		rec.Name = "COPYBOOK"
		if b.copyName != "" {
			rec.Name = strings.TrimPrefix(b.copyName, "COPY ")
		}
		b.stack = []*layout.Field{root}
	} else {
		rec.Name = top.Name
		if top.Redefines != "" {
			top.Note = "redefine el registro " + top.Redefines
			top.Redefines = ""
		}
		root.Children = []*layout.Field{top}
		b.stack = []*layout.Field{root, top}
	}
	b.record = rec
	b.res.Records = append(b.res.Records, rec)
}

// finalize marca los grupos vacíos.
func finalize(f *layout.Field, b *builder) {
	for _, c := range f.Children {
		if c.Type == layout.TypeGroup && len(c.Children) == 0 {
			c.Type = layout.TypeUnknown
			b.res.Warnings = append(b.res.Warnings, fmt.Sprintf("línea %d: %s no tiene PIC ni campos hijos", c.Line, c.Name))
		}
		finalize(c, b)
	}
}
