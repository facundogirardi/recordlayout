// Package export escribe los diseños en JSON, CSV o como tabla de texto.
package export

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/facundogirardi/recordlayout/analyze"
	"github.com/facundogirardi/recordlayout/layout"
)

// Options controla la exportación.
type Options struct {
	ExpandOccurs bool
	Source       string // nombre del archivo analizado
}

// RecordDoc es un registro listo para serializar.
type RecordDoc struct {
	Name    string        `json:"registro"`
	Section string        `json:"seccion,omitempty"`
	Length  int           `json:"longitud"`
	Totals  layout.Totals `json:"totales"`
	Fields  []layout.Row  `json:"campos"`
}

// Document es el JSON completo.
type Document struct {
	Source     string          `json:"fuente,omitempty"`
	Language   string          `json:"lenguaje"`
	Confidence float64         `json:"confianza_deteccion"`
	Records    []RecordDoc     `json:"registros"`
	Imports    []layout.Import `json:"importados"`
	Totals     GlobalTotals    `json:"totales"`
	Warnings   []string        `json:"advertencias"`
}

// GlobalTotals resume todo el análisis.
type GlobalTotals struct {
	Records    int `json:"registros"`
	Fields     int `json:"campos_elementales"`
	Groups     int `json:"grupos"`
	Bytes      int `json:"bytes_totales"`
	Imports    int `json:"importados"`
	Unresolved int `json:"importados_sin_resolver"`
}

// Build arma el documento a partir del reporte.
func Build(rep *analyze.Report, opt Options) Document {
	doc := Document{
		Source:     opt.Source,
		Language:   rep.Language,
		Confidence: rep.Detection.Confidence,
		Imports:    rep.Imports,
		Warnings:   rep.Warnings,
	}
	if doc.Imports == nil {
		doc.Imports = []layout.Import{}
	}
	if doc.Warnings == nil {
		doc.Warnings = []string{}
	}
	for _, r := range rep.Records {
		t := r.ComputeTotals()
		doc.Records = append(doc.Records, RecordDoc{
			Name: r.Name, Section: r.Section, Length: r.Length(), Totals: t, Fields: r.Flatten(opt.ExpandOccurs),
		})
		doc.Totals.Records++
		doc.Totals.Fields += t.Elementary
		doc.Totals.Groups += t.Groups
		doc.Totals.Bytes += t.Length
	}
	for _, i := range rep.Imports {
		doc.Totals.Imports++
		if !i.Resolved {
			doc.Totals.Unresolved++
		}
	}
	return doc
}

// JSON escribe el documento con sangría.
func JSON(w io.Writer, doc Document) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

// CSVHeader son las columnas del CSV de campos.
var CSVHeader = []string{
	"registro", "seccion", "nivel", "campo", "ruta", "tipo", "tipo_descripcion", "formato", "uso",
	"desde", "hasta", "longitud", "longitud_total", "digitos", "decimales", "con_signo",
	"ocurrencias", "redefine", "linea", "nota",
}

// CSV escribe un campo por fila (separador configurable: ',' o ';' para Excel en español).
func CSV(w io.Writer, doc Document, sep rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = sep
	if err := cw.Write(CSVHeader); err != nil {
		return err
	}
	itoa := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	for _, r := range doc.Records {
		for _, f := range r.Fields {
			signed := ""
			if f.Signed {
				signed = "S"
			}
			row := []string{
				r.Name, r.Section, strconv.Itoa(f.Level), f.Name, f.Path, f.Type, f.Description, f.Format, f.Usage,
				strconv.Itoa(f.Start), strconv.Itoa(f.End), strconv.Itoa(f.Length), strconv.Itoa(f.TotalLength),
				itoa(f.Digits), itoa(f.Decimals), signed, itoa(f.Occurs), f.Redefines, itoa(f.Line), f.Note,
			}
			if err := cw.Write(row); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

// TotalsCSV escribe una fila de totales por registro.
func TotalsCSV(w io.Writer, doc Document, sep rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = sep
	_ = cw.Write([]string{"registro", "seccion", "longitud", "campos_elementales", "grupos", "redefines",
		"campos_con_occurs", "bytes_numericos", "bytes_alfanumericos"})
	for _, r := range doc.Records {
		t := r.Totals
		_ = cw.Write([]string{r.Name, r.Section, strconv.Itoa(t.Length), strconv.Itoa(t.Elementary),
			strconv.Itoa(t.Groups), strconv.Itoa(t.Redefines), strconv.Itoa(t.WithOccurs),
			strconv.Itoa(t.NumericSize), strconv.Itoa(t.TextSize)})
	}
	cw.Flush()
	return cw.Error()
}

// Table escribe una tabla legible para la terminal.
func Table(w io.Writer, doc Document) error {
	for i, r := range doc.Records {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s  [%s]  longitud %d\n", r.Name, r.Section, r.Length)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NIV\tCAMPO\tTIPO\tFORMATO\tDESDE\tHASTA\tLONG\tOCC\tNOTA")
		for _, f := range r.Fields {
			indent := strings.Repeat("  ", max(0, depth(f.Path)))
			occ := ""
			if f.Occurs > 1 {
				occ = strconv.Itoa(f.Occurs)
			}
			format := f.Format
			if f.Usage != "" {
				format = strings.TrimSpace(format + " " + f.Usage)
			}
			note := f.Note
			if f.Redefines != "" {
				note = strings.TrimSpace("REDEFINES " + f.Redefines + " " + note)
			}
			fmt.Fprintf(tw, "%02d\t%s%s\t%s\t%s\t%d\t%d\t%d\t%s\t%s\n",
				f.Level, indent, f.Name, f.Type, format, f.Start, f.End, f.Length, occ, note)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		t := r.Totals
		fmt.Fprintf(w, "Totales: %d campos, %d grupos, %d bytes numéricos, %d alfanuméricos, %d REDEFINES, %d con OCCURS\n",
			t.Elementary, t.Groups, t.NumericSize, t.TextSize, t.Redefines, t.WithOccurs)
	}
	return nil
}

func depth(path string) int { return strings.Count(path, ".") }
