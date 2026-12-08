// Package analyze une detección de lenguaje, parsers y resolución de diseños importados.
package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/facundogirardi/recordlayout/cobol"
	"github.com/facundogirardi/recordlayout/detect"
	"github.com/facundogirardi/recordlayout/layout"
	"github.com/facundogirardi/recordlayout/natural"
)

// Library resuelve diseños importados (copybooks, LDA/PDA/GDA) por nombre.
type Library map[string]string

// Add agrega un archivo; el nombre se toma sin extensión y en mayúsculas.
func (l Library) Add(filename, content string) {
	name := strings.ToUpper(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))
	l[name] = content
}

// Lookup busca sin distinguir mayúsculas.
func (l Library) Lookup(name string) (string, bool) {
	t, ok := l[strings.ToUpper(strings.Trim(name, `'"`))]
	return t, ok
}

// LoadDir carga todos los archivos de texto de una carpeta (no recursivo).
func LoadDir(dir string) (Library, error) {
	lib := Library{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		lib.Add(e.Name(), string(b))
	}
	return lib, nil
}

// Report es el resultado completo del análisis.
type Report struct {
	Detection detect.Result
	*layout.Result
}

// Run analiza src. Si language está vacío, se detecta automáticamente.
func Run(src, language string, lib Library) (*Report, error) {
	det := detect.Detect(src)
	if language == "" {
		language = det.Language
	}
	var res *layout.Result
	switch strings.ToLower(language) {
	case detect.COBOL:
		res = cobol.Parse(src, cobol.Resolver(lib.Lookup))
	case detect.Natural:
		res = natural.Parse(src, natural.Resolver(lib.Lookup))
	default:
		return nil, fmt.Errorf("no se pudo detectar el lenguaje (puntaje COBOL %d, Natural %d): indicalo explícitamente", det.Cobol, det.Natural)
	}
	if len(res.Records) == 0 {
		res.Warnings = append(res.Warnings, "no se encontraron diseños de registro")
	}
	return &Report{Detection: det, Result: res}, nil
}
