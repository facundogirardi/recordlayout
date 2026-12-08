// recordlayout genera el diseño de registro (campos, tipos, posiciones y totales)
// de copybooks COBOL y data areas / programas Natural, en JSON, CSV o tabla.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/facundogirardi/recordlayout/analyze"
	"github.com/facundogirardi/recordlayout/detect"
	"github.com/facundogirardi/recordlayout/export"
)

const usage = `recordlayout - diseño de registro de Natural y COBOL

Uso:
  recordlayout [opciones] <archivo | ->

Opciones:
  -lang natural|cobol   lenguaje del fuente (si se omite, se pregunta)
  -f json|csv|tabla     formato de salida (por defecto: tabla)
  -o archivo            archivo de salida (por defecto: stdout)
  -I carpeta            dónde buscar copybooks y data areas (por defecto: la del archivo)
  -sep ,|;              separador del CSV (por defecto: ,)
  -expand               despliega cada OCCURS en sus ocurrencias
  -y                    no preguntar: usar el lenguaje detectado

Ejemplos:
  recordlayout CLIENTE.cpy
  recordlayout -lang natural -f json -o cliente.json CLIL001.NSL
  recordlayout -f csv -sep ";" -o movim.csv MOVIM.cbl
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("recordlayout", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	lang := fs.String("lang", "", "")
	format := fs.String("f", "tabla", "")
	out := fs.String("o", "", "")
	libDir := fs.String("I", "", "")
	sep := fs.String("sep", ",", "")
	expand := fs.Bool("expand", false, "")
	yes := fs.Bool("y", false, "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("indicá un archivo")
	}
	path := fs.Arg(0)

	var src []byte
	var err error
	if path == "-" {
		src, err = io.ReadAll(stdin)
	} else {
		src, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}

	lib := analyze.Library{}
	dir := *libDir
	if dir == "" && path != "-" {
		dir = filepath.Dir(path)
	}
	if dir != "" {
		if lib, err = analyze.LoadDir(dir); err != nil {
			return err
		}
	}

	language := strings.ToLower(*lang)
	if language != "" && language != detect.COBOL && language != detect.Natural {
		return fmt.Errorf("lenguaje %q no soportado (natural o cobol)", *lang)
	}
	if language == "" {
		det := detect.Detect(string(src))
		if !*yes && path != "-" && isTerminal(stdin) {
			language = ask(stdin, stderr, det)
		} else {
			language = det.Language
		}
	}

	rep, err := analyze.Run(string(src), language, lib)
	if err != nil {
		return err
	}
	doc := export.Build(rep, export.Options{ExpandOccurs: *expand, Source: filepath.Base(path)})

	var buf bytes.Buffer
	sepRune := ','
	if *sep == ";" || *sep == "semicolon" {
		sepRune = ';'
	}
	switch strings.ToLower(*format) {
	case "json":
		err = export.JSON(&buf, doc)
	case "csv":
		err = export.CSV(&buf, doc, sepRune)
	case "tabla", "table", "txt":
		err = export.Table(&buf, doc)
	default:
		return fmt.Errorf("formato %q no soportado (json, csv o tabla)", *format)
	}
	if err != nil {
		return err
	}

	if *out == "" {
		_, err = stdout.Write(buf.Bytes())
	} else {
		err = os.WriteFile(*out, buf.Bytes(), 0o644)
		if err == nil && strings.EqualFold(*format, "csv") {
			var tb bytes.Buffer
			_ = export.TotalsCSV(&tb, doc, sepRune)
			totals := strings.TrimSuffix(*out, filepath.Ext(*out)) + "_totales.csv"
			err = os.WriteFile(totals, tb.Bytes(), 0o644)
			fmt.Fprintln(stderr, "Totales por registro en", totals)
		}
	}
	if err != nil {
		return err
	}
	summary(stderr, doc)
	return nil
}

// ask pregunta el lenguaje mostrando lo detectado como opción por defecto.
func ask(in io.Reader, out io.Writer, det detect.Result) string {
	def := "1"
	if det.Language == detect.Natural {
		def = "2"
	}
	if det.Language != detect.Unknown {
		fmt.Fprintf(out, "Lenguaje detectado: %s (confianza %.0f%%)\n", strings.ToUpper(det.Language), det.Confidence*100)
	}
	r := bufio.NewReader(in)
	for {
		fmt.Fprintf(out, "¿En qué lenguaje está el diseño?\n  1) COBOL\n  2) Natural (Software AG)\nOpción [%s]: ", def)
		line, err := r.ReadString('\n')
		choice := strings.ToLower(strings.TrimSpace(line))
		if choice == "" {
			choice = def
		}
		switch choice {
		case "1", "cobol", "c":
			return detect.COBOL
		case "2", "natural", "n":
			return detect.Natural
		}
		if err != nil {
			return det.Language
		}
		fmt.Fprintln(out, "Opción inválida.")
	}
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func summary(w io.Writer, doc export.Document) {
	fmt.Fprintf(w, "\n%s: %d registros, %d campos, %d bytes", strings.ToUpper(doc.Language),
		doc.Totals.Records, doc.Totals.Fields, doc.Totals.Bytes)
	if doc.Totals.Imports > 0 {
		fmt.Fprintf(w, ", %d importados (%d sin resolver)", doc.Totals.Imports, doc.Totals.Unresolved)
	}
	fmt.Fprintln(w)
	for _, i := range doc.Imports {
		if !i.Resolved {
			fmt.Fprintf(w, "  sin resolver: %s %s (línea %d)\n", i.Kind, i.Name, i.Line)
		}
	}
	for _, warn := range doc.Warnings {
		fmt.Fprintln(w, "  aviso:", warn)
	}
}
