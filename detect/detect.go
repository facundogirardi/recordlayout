// Package detect distingue fuentes Natural de COBOL con un sistema de puntajes.
package detect

import "regexp"

// Lenguajes soportados.
const (
	Natural = "natural"
	COBOL   = "cobol"
	Unknown = "desconocido"
)

type rule struct {
	re     *regexp.Regexp
	points int
}

var cobolRules = []rule{
	{regexp.MustCompile(`(?im)\bPIC(TURE)?\s+(IS\s+)?[SX9AVZ]`), 3},
	{regexp.MustCompile(`(?im)^.{0,7}\s*(IDENTIFICATION|DATA|PROCEDURE|ENVIRONMENT)\s+DIVISION\s*\.`), 5},
	{regexp.MustCompile(`(?im)^.{0,7}\s*(WORKING-STORAGE|LINKAGE|FILE|LOCAL-STORAGE)\s+SECTION\s*\.`), 4},
	{regexp.MustCompile(`(?im)^.{0,7}\s*0?1\s+[A-Z0-9][A-Z0-9-]*\s*\.`), 2},
	{regexp.MustCompile(`(?im)\bCOMP(UTATIONAL)?(-[1-5])?\b`), 1},
	{regexp.MustCompile(`(?im)\bOCCURS\s+\d+`), 1},
	{regexp.MustCompile(`(?im)^.{0,7}\s*COPY\s+[A-Z0-9-]+`), 2},
	{regexp.MustCompile(`(?im)^\s{6}[*/]`), 1},
}

var naturalRules = []rule{
	{regexp.MustCompile(`(?im)^\s*DEFINE\s+DATA\b`), 6},
	{regexp.MustCompile(`(?im)^\s*END-DEFINE\b`), 5},
	{regexp.MustCompile(`(?im)^\s*\d{1,2}\s+#?[A-Z][\w#\-]*\s*\(\s*[AUNPIFBLDTC]\d*([.,]\d+)?\s*(/[^)]*)?\)`), 3},
	{regexp.MustCompile(`(?im)\bVIEW\s+OF\b`), 3},
	{regexp.MustCompile(`(?im)^\s*(LOCAL|PARAMETER|GLOBAL)\s+USING\b`), 4},
	{regexp.MustCompile(`(?im)^\s*(END-READ|END-FIND|END-IF|END-DECIDE|END-REPEAT|END-FOR)\b`), 1},
	{regexp.MustCompile(`(?im)^\s*(READ|FIND)\s+\S+\s+(BY|WITH)\b`), 1},
	{regexp.MustCompile(`(?im)^\s*(CALLNAT|FETCH|PERFORM|ESCAPE\s+(TOP|BOTTOM))\b`), 1},
	{regexp.MustCompile(`(?m)^\*\*?\s`), 1},
}

func score(src string, rules []rule) int {
	total := 0
	for _, r := range rules {
		if n := len(r.re.FindAllStringIndex(src, 5)); n > 0 {
			total += r.points * min(n, 3)
		}
	}
	return total
}

// Result es el lenguaje detectado con su confianza (0 a 1).
type Result struct {
	Language   string  `json:"lenguaje"`
	Confidence float64 `json:"confianza"`
	Cobol      int     `json:"puntaje_cobol"`
	Natural    int     `json:"puntaje_natural"`
}

// Detect evalúa el fuente.
func Detect(src string) Result {
	c, n := score(src, cobolRules), score(src, naturalRules)
	r := Result{Language: Unknown, Cobol: c, Natural: n}
	if c+n < 3 || c == n {
		return r
	}
	if c > n {
		r.Language = COBOL
		r.Confidence = float64(c) / float64(c+n)
	} else {
		r.Language = Natural
		r.Confidence = float64(n) / float64(c+n)
	}
	return r
}
