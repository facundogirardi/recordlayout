package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/facundogirardi/recordlayout/detect"
)

func TestAsk(t *testing.T) {
	var out bytes.Buffer
	det := detect.Result{Language: detect.COBOL, Confidence: 0.9}
	if got := ask(strings.NewReader("\n"), &out, det); got != detect.COBOL {
		t.Errorf("Enter debería aceptar lo detectado, got %s", got)
	}
	if !strings.Contains(out.String(), "Lenguaje detectado: COBOL (confianza 90%)") {
		t.Errorf("salida: %s", out.String())
	}
	if got := ask(strings.NewReader("x\n2\n"), &out, det); got != detect.Natural {
		t.Errorf("opción 2 = %s", got)
	}
	if !strings.Contains(out.String(), "Opción inválida") {
		t.Error("no avisó la opción inválida")
	}
}

func TestRun_JSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"-y", "-f", "json", "../../testdata/MOVIM.cbl"}, strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	var doc struct {
		Language string `json:"lenguaje"`
		Records  []struct {
			Name   string `json:"registro"`
			Length int    `json:"longitud"`
		} `json:"registros"`
		Imports []struct {
			Name     string `json:"nombre"`
			Resolved bool   `json:"resuelto"`
		} `json:"importados"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Language != "cobol" || len(doc.Records) != 5 || doc.Records[3].Length != 143 {
		t.Errorf("doc = %+v", doc)
	}
	// CLIENTE.cpy está en la misma carpeta: se resuelve solo
	if !doc.Imports[0].Resolved || doc.Imports[1].Resolved {
		t.Errorf("imports = %+v", doc.Imports)
	}
	if !strings.Contains(stderr.String(), "sin resolver: COPY TABLAS") {
		t.Errorf("stderr = %s", stderr.String())
	}
}

func TestRun_CSVConTotales(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "lda.csv")
	var stdout, stderr bytes.Buffer
	err := run([]string{"-lang", "natural", "-f", "csv", "-sep", ";", "-o", out, "../../testdata/CLIL001.NSL"},
		strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	csv, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(csv), "registro;seccion;nivel;campo") || !strings.Contains(string(csv), "#CLIENTE;LOCAL;2;#SALDO;") {
		t.Errorf("csv:\n%s", csv)
	}
	tot, err := os.ReadFile(filepath.Join(dir, "lda_totales.csv"))
	if err != nil || !strings.Contains(string(tot), "#CLIENTE;LOCAL;144;") {
		t.Errorf("totales:\n%s (%v)", tot, err)
	}
}

func TestRun_Errores(t *testing.T) {
	var o, e bytes.Buffer
	if err := run([]string{"-lang", "rpg", "../../testdata/MOVIM.cbl"}, nil, &o, &e); err == nil {
		t.Error("lenguaje inválido debería fallar")
	}
	if err := run([]string{"-y", "-f", "xml", "../../testdata/MOVIM.cbl"}, nil, &o, &e); err == nil {
		t.Error("formato inválido debería fallar")
	}
}
