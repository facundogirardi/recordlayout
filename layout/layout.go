// Package layout define el modelo común de un diseño de registro (Natural o COBOL),
// calcula posiciones (desde/hasta) y totales, y lo aplana para exportarlo.
package layout

import (
	"fmt"
	"sort"
	"strings"
)

// Tipos de dato normalizados.
const (
	TypeGroup        = "grupo"
	TypeView         = "vista"
	TypeAlphanumeric = "alfanumerico"
	TypeAlphabetic   = "alfabetico"
	TypeNational     = "nacional"
	TypeUnicode      = "unicode"
	TypeZoned        = "numerico"
	TypePacked       = "empaquetado"
	TypeBinary       = "binario"
	TypeInteger      = "entero"
	TypeFloat        = "flotante"
	TypeEdited       = "editado"
	TypeAlnumEdited  = "alfanumerico-editado"
	TypeLogical      = "logico"
	TypeDate         = "fecha"
	TypeTime         = "hora"
	TypeControl      = "control"
	TypeIndex        = "indice"
	TypeUnknown      = "desconocido"
)

// Descriptions explica cada tipo para humanos.
var Descriptions = map[string]string{
	TypeGroup:        "Grupo / estructura",
	TypeView:         "Vista ADABAS",
	TypeAlphanumeric: "Alfanumérico",
	TypeAlphabetic:   "Alfabético",
	TypeNational:     "Nacional (UTF-16)",
	TypeUnicode:      "Unicode",
	TypeZoned:        "Numérico desempaquetado (zoned)",
	TypePacked:       "Numérico empaquetado (COMP-3 / P)",
	TypeBinary:       "Binario",
	TypeInteger:      "Entero",
	TypeFloat:        "Punto flotante",
	TypeEdited:       "Numérico editado",
	TypeAlnumEdited:  "Alfanumérico editado",
	TypeLogical:      "Lógico",
	TypeDate:         "Fecha",
	TypeTime:         "Hora",
	TypeControl:      "Variable de control",
	TypeIndex:        "Índice / puntero",
	TypeUnknown:      "Desconocido",
}

// Field es un campo (elemental o grupo) del diseño.
type Field struct {
	Level     int
	Name      string
	Type      string
	Format    string // PIC de COBOL o formato Natural, tal cual el fuente
	Usage     string // COBOL: DISPLAY, COMP-3, ...
	Size      int    // bytes de una ocurrencia (para elementales lo fija el parser)
	Digits    int
	Decimals  int
	Signed    bool
	Occurs    int    // 0 o 1 = sin OCCURS
	Redefines string // nombre del campo que redefine
	Line      int
	Note      string
	Children  []*Field

	Start int // 1-based, calculado por Compute
}

// IsGroup indica si el campo tiene hijos.
func (f *Field) IsGroup() bool { return f.Type == TypeGroup || f.Type == TypeView }

// Times devuelve la cantidad de ocurrencias (mínimo 1).
func (f *Field) Times() int {
	if f.Occurs > 1 {
		return f.Occurs
	}
	return 1
}

// TotalSize es el tamaño de todas las ocurrencias.
func (f *Field) TotalSize() int { return f.Size * f.Times() }

// End es la última posición que ocupa (incluye todas las ocurrencias).
func (f *Field) End() int {
	if f.TotalSize() == 0 {
		return f.Start
	}
	return f.Start + f.TotalSize() - 1
}

// Record es un diseño de registro (un 01 de COBOL o una estructura de nivel 1 de Natural).
type Record struct {
	Name    string
	Section string // FILE SECTION, WORKING-STORAGE, LOCAL, PARAMETER, COPY X, LOCAL USING X...
	Root    *Field
}

// Length es la longitud total del registro.
func (r *Record) Length() int { return r.Root.TotalSize() }

// Compute calcula posiciones y tamaños de grupos. Debe llamarse después de armar el árbol.
func (r *Record) Compute() []string {
	var warnings []string
	computeField(r.Root, 1, &warnings)
	return warnings
}

func computeField(f *Field, start int, warnings *[]string) int {
	f.Start = start
	if !f.IsGroup() {
		return f.Size
	}
	cur, maxEnd := start, start
	for _, c := range f.Children {
		if c.Redefines != "" {
			target := findSibling(f.Children, c.Redefines)
			if target == nil {
				*warnings = append(*warnings, fmt.Sprintf("línea %d: %s redefine %s, que no existe en el mismo nivel", c.Line, c.Name, c.Redefines))
				computeField(c, cur, warnings)
				continue
			}
			computeField(c, target.Start, warnings)
			if c.TotalSize() > target.TotalSize() {
				*warnings = append(*warnings, fmt.Sprintf("línea %d: %s (%d bytes) es más largo que %s (%d bytes)", c.Line, c.Name, c.TotalSize(), target.Name, target.TotalSize()))
			}
			if end := c.Start + c.TotalSize(); end > maxEnd {
				maxEnd = end
			}
			continue
		}
		computeField(c, cur, warnings)
		cur += c.TotalSize()
		if cur > maxEnd {
			maxEnd = cur
		}
	}
	f.Size = maxEnd - start
	return f.Size
}

func findSibling(siblings []*Field, name string) *Field {
	for _, s := range siblings {
		if strings.EqualFold(s.Name, name) && s.Redefines == "" {
			return s
		}
	}
	return nil
}

// Row es un campo aplanado, listo para exportar.
type Row struct {
	Record      string `json:"-"`
	Level       int    `json:"nivel"`
	Name        string `json:"campo"`
	Path        string `json:"ruta"`
	Type        string `json:"tipo"`
	Description string `json:"tipo_descripcion"`
	Format      string `json:"formato,omitempty"`
	Usage       string `json:"uso,omitempty"`
	Start       int    `json:"desde"`
	End         int    `json:"hasta"`
	Length      int    `json:"longitud"`
	TotalLength int    `json:"longitud_total"`
	Digits      int    `json:"digitos,omitempty"`
	Decimals    int    `json:"decimales,omitempty"`
	Signed      bool   `json:"con_signo,omitempty"`
	Occurs      int    `json:"ocurrencias,omitempty"`
	Redefines   string `json:"redefine,omitempty"`
	Line        int    `json:"linea,omitempty"`
	Note        string `json:"nota,omitempty"`
}

// Flatten devuelve los campos en orden. Con expand, cada OCCURS se despliega en sus ocurrencias.
func (r *Record) Flatten(expand bool) []Row {
	var rows []Row
	for _, c := range r.Root.Children {
		flatten(r, c, "", 0, "", expand, &rows)
	}
	return rows
}

func flatten(r *Record, f *Field, parent string, shift int, suffix string, expand bool, rows *[]Row) {
	name := f.Name + suffix
	path := name
	if parent != "" {
		path = parent + "." + name
	}
	if expand && f.Occurs > 1 {
		for i := 0; i < f.Occurs; i++ {
			g := *f
			g.Occurs = 0
			flatten(r, &g, parent, shift+i*f.Size, fmt.Sprintf("%s(%d)", suffix, i+1), expand, rows)
		}
		return
	}
	*rows = append(*rows, Row{
		Record:      r.Name,
		Level:       f.Level,
		Name:        name,
		Path:        path,
		Type:        f.Type,
		Description: Descriptions[f.Type],
		Format:      f.Format,
		Usage:       f.Usage,
		Start:       f.Start + shift,
		End:         f.End() + shift,
		Length:      f.Size,
		TotalLength: f.TotalSize(),
		Digits:      f.Digits,
		Decimals:    f.Decimals,
		Signed:      f.Signed,
		Occurs:      f.Occurs,
		Redefines:   f.Redefines,
		Line:        f.Line,
		Note:        f.Note,
	})
	for _, c := range f.Children {
		flatten(r, c, path, shift, "", expand, rows)
	}
}

// TypeTotal acumula campos y bytes de un tipo.
type TypeTotal struct {
	Type   string `json:"tipo"`
	Fields int    `json:"campos"`
	Bytes  int    `json:"bytes"`
}

// Totals resume un registro.
type Totals struct {
	Length      int         `json:"longitud_registro"`
	Elementary  int         `json:"campos_elementales"`
	Groups      int         `json:"grupos"`
	Redefines   int         `json:"redefines"`
	WithOccurs  int         `json:"campos_con_occurs"`
	NumericSize int         `json:"bytes_numericos"`
	TextSize    int         `json:"bytes_alfanumericos"`
	ByType      []TypeTotal `json:"por_tipo"`
}

var numericTypes = map[string]bool{
	TypeZoned: true, TypePacked: true, TypeBinary: true, TypeInteger: true, TypeFloat: true, TypeEdited: true,
}

// ComputeTotals calcula los totales. Los bytes de campos dentro de REDEFINES no se suman
// (ocupan el mismo espacio que el campo redefinido).
func (r *Record) ComputeTotals() Totals {
	t := Totals{Length: r.Length()}
	by := map[string]*TypeTotal{}
	var walk func(f *Field, mult int, inRedefine bool)
	walk = func(f *Field, mult int, inRedefine bool) {
		mult *= f.Times()
		inRedefine = inRedefine || f.Redefines != ""
		if f.Redefines != "" {
			t.Redefines++
		}
		if f.Occurs > 1 {
			t.WithOccurs++
		}
		if f.IsGroup() {
			t.Groups++
			for _, c := range f.Children {
				walk(c, mult, inRedefine)
			}
			return
		}
		t.Elementary++
		tt := by[f.Type]
		if tt == nil {
			tt = &TypeTotal{Type: f.Type}
			by[f.Type] = tt
		}
		tt.Fields++
		if inRedefine {
			return
		}
		bytes := f.Size * mult
		tt.Bytes += bytes
		if numericTypes[f.Type] {
			t.NumericSize += bytes
		} else {
			t.TextSize += bytes
		}
	}
	for _, c := range r.Root.Children {
		walk(c, 1, false)
	}
	for _, v := range by {
		t.ByType = append(t.ByType, *v)
	}
	sort.Slice(t.ByType, func(i, j int) bool {
		if t.ByType[i].Bytes != t.ByType[j].Bytes {
			return t.ByType[i].Bytes > t.ByType[j].Bytes
		}
		return t.ByType[i].Type < t.ByType[j].Type
	})
	return t
}

// Import es un diseño externo referenciado por el programa (COPY, LOCAL USING...).
type Import struct {
	Name     string `json:"nombre"`
	Kind     string `json:"tipo"` // COPY, LOCAL USING, PARAMETER USING, GLOBAL USING
	Line     int    `json:"linea"`
	Resolved bool   `json:"resuelto"`
}

// Result es lo que devuelve cualquier parser.
type Result struct {
	Language string
	Records  []*Record
	Imports  []Import
	Warnings []string
}
