package cobol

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

func rowsByName(rows []layout.Row) map[string]layout.Row {
	m := map[string]layout.Row{}
	for _, r := range rows {
		m[r.Name] = r
	}
	return m
}

func TestCopybook(t *testing.T) {
	res := Parse(read(t, "CLIENTE.cpy"), nil)
	if len(res.Warnings) > 0 {
		t.Fatalf("advertencias: %v", res.Warnings)
	}
	if len(res.Records) != 1 {
		t.Fatalf("registros = %d", len(res.Records))
	}
	rec := res.Records[0]
	if rec.Name != "REG-CLIENTE" || rec.Length() != 143 {
		t.Errorf("registro %s de %d bytes, se esperaba REG-CLIENTE de 143", rec.Name, rec.Length())
	}
	m := rowsByName(rec.Flatten(false))
	tests := []struct {
		name             string
		start, end, size int
		typ              string
	}{
		{"CLI-NUMERO", 1, 10, 10, layout.TypeZoned},
		{"CLI-NOMBRE", 11, 40, 30, layout.TypeAlphanumeric},
		{"CLI-SALDO", 41, 47, 7, layout.TypePacked},
		{"CLI-FECHA-ALTA", 48, 55, 8, layout.TypeGroup},
		{"CLI-MES", 52, 53, 2, layout.TypeZoned},
		{"CLI-FECHA-NUM", 48, 55, 8, layout.TypeZoned},
		{"CLI-CANT-CUENTAS", 56, 57, 2, layout.TypeBinary},
		{"CLI-CUENTAS", 58, 122, 13, layout.TypeGroup},
		{"CTA-TIPO", 70, 70, 1, layout.TypeAlphanumeric},
		{"CLI-IMPORTE-ED", 123, 133, 11, layout.TypeEdited},
		{"FILLER", 134, 143, 10, layout.TypeAlphanumeric},
	}
	for _, tt := range tests {
		r, ok := m[tt.name]
		if !ok {
			t.Errorf("falta %s", tt.name)
			continue
		}
		if r.Start != tt.start || r.End != tt.end || r.Length != tt.size || r.Type != tt.typ {
			t.Errorf("%s: %d-%d (%d) %s; se esperaba %d-%d (%d) %s",
				tt.name, r.Start, r.End, r.Length, r.Type, tt.start, tt.end, tt.size, tt.typ)
		}
	}
	saldo := m["CLI-SALDO"]
	if saldo.Digits != 13 || saldo.Decimals != 2 || !saldo.Signed || saldo.Usage != "COMP-3" {
		t.Errorf("CLI-SALDO = %+v", saldo)
	}
	if m["CLI-FECHA-NUM"].Redefines != "CLI-FECHA-ALTA" || m["CLI-CUENTAS"].Occurs != 5 {
		t.Error("REDEFINES / OCCURS no registrados")
	}
	if ed := m["CLI-IMPORTE-ED"]; ed.Digits != 8 || ed.Decimals != 2 {
		t.Errorf("editado: %+v", ed)
	}
	if m["REG-CLIENTE"].Path != "REG-CLIENTE" || m["CLI-MES"].Path != "REG-CLIENTE.CLI-FECHA-ALTA.CLI-MES" {
		t.Errorf("rutas: %q %q", m["REG-CLIENTE"].Path, m["CLI-MES"].Path)
	}

	tot := rec.ComputeTotals()
	if tot.Length != 143 || tot.Redefines != 1 || tot.WithOccurs != 1 {
		t.Errorf("totales = %+v", tot)
	}
	// 10 + 7 + 8 + 2 + 11 bytes numéricos (el REDEFINES no se suma)
	if tot.NumericSize != 38 || tot.TextSize != 30+65+10 {
		t.Errorf("bytes numéricos %d, alfanuméricos %d", tot.NumericSize, tot.TextSize)
	}
}

func TestExpandOccurs(t *testing.T) {
	rec := Parse(read(t, "CLIENTE.cpy"), nil).Records[0]
	m := rowsByName(rec.Flatten(true))
	r, ok := m["CLI-CUENTAS(3)"]
	if !ok || r.Start != 58+26 || r.End != 58+38 {
		t.Fatalf("CLI-CUENTAS(3) = %+v", r)
	}
	var tipos []layout.Row
	for _, row := range rec.Flatten(true) {
		if row.Name == "CTA-TIPO" {
			tipos = append(tipos, row)
		}
	}
	if len(tipos) != 5 || tipos[4].Start != 58+4*13+12 || tipos[4].Path != "REG-CLIENTE.CLI-CUENTAS(5).CTA-TIPO" {
		t.Errorf("CTA-TIPO expandido: %d, último %+v", len(tipos), tipos[len(tipos)-1])
	}
}

func TestPrograma(t *testing.T) {
	cliente := read(t, "CLIENTE.cpy")
	res := Parse(read(t, "MOVIM.cbl"), func(name string) (string, bool) {
		if strings.EqualFold(name, "CLIENTE") {
			return cliente, true
		}
		return "", false
	})
	var names, sections []string
	for _, r := range res.Records {
		names = append(names, r.Name)
		sections = append(sections, r.Section)
	}
	wantNames := []string{"REG-MOVIMIENTO", "WS-CONTADORES", "WS-TOTAL", "REG-CLIENTE", "LK-PARAMETROS"}
	if strings.Join(names, ",") != strings.Join(wantNames, ",") {
		t.Fatalf("registros = %v", names)
	}
	if sections[0] != "FD MOVIMIENTOS" || sections[3] != "WORKING-STORAGE (COPY CLIENTE)" || sections[4] != "LINKAGE" {
		t.Errorf("secciones = %v", sections)
	}
	if res.Records[0].Length() != 12+8+6+1 {
		t.Errorf("REG-MOVIMIENTO = %d", res.Records[0].Length())
	}
	// USAGE COMP del grupo se hereda: dos PIC 9(7) binarios de 4 bytes
	if res.Records[1].Length() != 8 {
		t.Errorf("WS-CONTADORES = %d", res.Records[1].Length())
	}
	if res.Records[3].Length() != 143 {
		t.Errorf("copybook incluido = %d", res.Records[3].Length())
	}
	if _, ok := rowsByName(res.Records[3].Flatten(false))["WS-CLI-NUMERO"]; !ok {
		t.Error("REPLACING no renombró CLI-NUMERO a WS-CLI-NUMERO")
	}
	if len(res.Imports) != 2 || !res.Imports[0].Resolved || res.Imports[1].Resolved || res.Imports[1].Name != "TABLAS" {
		t.Errorf("imports = %+v", res.Imports)
	}
}

func TestFormatoLibreYErrores(t *testing.T) {
	src := "01 REG.\n  05 A PIC X(3).\n  05 B PIC 9(20) COMP.\n  05 C.\n  05 D PIC Q(2).\n"
	res := Parse(src, nil)
	joined := strings.Join(res.Warnings, "\n")
	for _, want := range []string{"hasta 18 dígitos", "C no tiene PIC", `símbolo "Q"`} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta advertencia %q en:\n%s", want, joined)
		}
	}
}

func TestPic(t *testing.T) {
	tests := []struct {
		pic             string
		typ             string
		display, digits int
		decimals        int
	}{
		{"X(5)", layout.TypeAlphanumeric, 5, 0, 0},
		{"S9(5)V9(2)", layout.TypeZoned, 7, 7, 2},
		{"-ZZ,ZZ9.99", layout.TypeEdited, 10, 7, 2},
		{"9(4)CR", layout.TypeEdited, 6, 4, 0},
		{"XXBXX", layout.TypeAlnumEdited, 5, 0, 0},
		{"N(10)", layout.TypeNational, 20, 0, 0},
	}
	for _, tt := range tests {
		info, err := analyzePic(tt.pic)
		if err != nil {
			t.Errorf("%s: %v", tt.pic, err)
			continue
		}
		if info.Type != tt.typ || info.Display != tt.display || info.Digits != tt.digits || info.Decimals != tt.decimals {
			t.Errorf("%s = %+v", tt.pic, info)
		}
	}
}
