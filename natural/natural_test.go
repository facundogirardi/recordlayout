package natural

import (
	"os"
	"strings"
	"testing"

	"github.com/facundogirardi/recordlayout/layout"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func find(t *testing.T, res *layout.Result, name string) *layout.Record {
	t.Helper()
	for _, r := range res.Records {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no existe el registro %s", name)
	return nil
}

func byName(rows []layout.Row) map[string]layout.Row {
	m := map[string]layout.Row{}
	for _, r := range rows {
		m[r.Name] = r
	}
	return m
}

func TestDataArea(t *testing.T) {
	res := Parse(read(t, "CLIL001.NSL"), nil)
	if len(res.Warnings) > 0 {
		t.Fatalf("advertencias: %v", res.Warnings)
	}
	cli := find(t, res, "#CLIENTE")
	// N10=10, A30=30, P11.2=7, D=4, L=1, 5 x (12+1)=65, N7.2 x 3 = 27
	if cli.Length() != 10+30+7+4+1+65+27 {
		t.Errorf("longitud = %d", cli.Length())
	}
	m := byName(cli.Flatten(false))
	tests := []struct {
		name       string
		start, len int
		typ        string
	}{
		{"#NUMERO", 1, 10, layout.TypeZoned},
		{"#NOMBRE", 11, 30, layout.TypeAlphanumeric},
		{"#SALDO", 41, 7, layout.TypePacked},
		{"#FECHA-ALTA", 48, 4, layout.TypeDate},
		{"#ACTIVO", 52, 1, layout.TypeLogical},
		{"#CUENTAS", 53, 13, layout.TypeGroup},
		{"#CTA-TIPO", 65, 1, layout.TypeAlphanumeric},
		{"#ULT-MOVIM", 118, 9, layout.TypeZoned},
	}
	for _, tt := range tests {
		r := m[tt.name]
		if r.Start != tt.start || r.Length != tt.len || r.Type != tt.typ {
			t.Errorf("%s: desde %d, long %d, %s; se esperaba %d, %d, %s", tt.name, r.Start, r.Length, r.Type, tt.start, tt.len, tt.typ)
		}
	}
	if s := m["#SALDO"]; s.Digits != 13 || s.Decimals != 2 || s.Format != "P11.2" {
		t.Errorf("#SALDO = %+v", s)
	}
	if u := m["#ULT-MOVIM"]; u.Occurs != 3 || u.TotalLength != 27 || u.End != 144 {
		t.Errorf("#ULT-MOVIM = %+v", u)
	}
	if c := m["#CUENTAS"]; c.Occurs != 5 || c.End != 117 {
		t.Errorf("#CUENTAS = %+v", c)
	}
	red := find(t, res, "REDEFINE #CLIENTE")
	if red.Length() != 10 {
		t.Errorf("REDEFINE = %d", red.Length())
	}
}

func TestPrograma(t *testing.T) {
	lda := read(t, "CLIL001.NSL")
	res := Parse(read(t, "CLIP001.NSP"), func(name string) (string, bool) {
		if name == "CLIL001" {
			return lda, true
		}
		return "", false
	})

	if len(res.Imports) != 2 || !res.Imports[0].Resolved || res.Imports[1].Resolved || res.Imports[1].Name != "CTAL002" {
		t.Errorf("imports = %+v", res.Imports)
	}
	params := find(t, res, "VARIABLES PARAMETER")
	if params.Length() != 12 || params.Section != "PARAMETER" {
		t.Errorf("parámetros = %d %s", params.Length(), params.Section)
	}
	if cli := find(t, res, "#CLIENTE"); cli.Section != "LOCAL USING CLIL001" {
		t.Errorf("sección del LDA = %q", cli.Section)
	}

	view := find(t, res, "CLIENTES")
	vm := byName(view.Flatten(false))
	if vm["CLIENTES"].Type != layout.TypeView || vm["NUMERO"].Type != layout.TypeUnknown || vm["NOMBRE"].Length != 30 {
		t.Errorf("vista = %+v", vm)
	}
	if !strings.Contains(vm["NUMERO"].Note, "DDM") {
		t.Errorf("nota = %q", vm["NUMERO"].Note)
	}

	reg := find(t, res, "#REG-SALIDA")
	rm := byName(reg.Flatten(false))
	if reg.Length() != 10+30+8+5 {
		t.Errorf("#REG-SALIDA = %d", reg.Length())
	}
	if rm["#R-SUC"].Start != 51 || rm["REDEFINE #R-FILLER"].Start != 49 || rm["#R-FILLER"].Start != 49 {
		t.Errorf("redefine interno: %+v / %+v", rm["#R-SUC"], rm["REDEFINE #R-FILLER"])
	}

	vars := find(t, res, "VARIABLES LOCAL")
	vm2 := byName(vars.Flatten(false))
	if vm2["#I"].Length != 4 || vm2["#TOTAL"].Length != 9 || vm2["#MENSAJE"].Length != 0 || vm2["#TEXTOS"].TotalLength != 40 {
		t.Errorf("variables = %+v", vm2)
	}
	for _, w := range res.Warnings {
		if !strings.Contains(w, "DDM") {
			t.Errorf("advertencia inesperada: %s", w)
		}
	}
}

func TestListadoDelEditor(t *testing.T) {
	src := `I T L Name                             F Leng Index/Init/EM/Name/Comment
- - - -------------------------------- - ---- ---------------------------------
    1 #REG
    2 #COD                             A    5
    2 #IMPORTE                         P  7.2
    2 #TABLA                           N    3 (1:4)
`
	res := Parse(src, nil)
	reg := find(t, res, "#REG")
	if reg.Length() != 5+5+12 {
		t.Errorf("longitud = %d, advertencias %v", reg.Length(), res.Warnings)
	}
}

func TestErrores(t *testing.T) {
	src := "DEFINE DATA LOCAL\n1 #A (I3)\n1 #B (X5)\n1 #G\n2 #C (A3/1:V)\nEND-DEFINE\n"
	joined := strings.Join(Parse(src, nil).Warnings, "\n")
	for _, want := range []string{"I debe ser 1, 2 o 4", `formato "X5"`, "variable o no numérica"} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta %q en:\n%s", want, joined)
		}
	}
}
