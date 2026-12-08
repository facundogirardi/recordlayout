# recordlayout

[![CI](https://github.com/facundogirardi/recordlayout/actions/workflows/ci.yml/badge.svg)](https://github.com/facundogirardi/recordlayout/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)

Genera el **diseño de registro** de un copybook **COBOL** o de una data area / programa **Natural (Software AG)**: cada campo con su **tipo de dato, desde, hasta, longitud, dígitos, decimales, OCCURS y REDEFINES**, más los **totales** del registro. Exporta a **JSON**, **CSV** o una tabla para la terminal.

Es la documentación que todo proyecto de migración necesita y que casi nunca está actualizada: sale directo del fuente, en segundos.

```
$ recordlayout testdata/CLIENTE.cpy
Lenguaje detectado: COBOL (confianza 100%)
¿En qué lenguaje está el diseño?
  1) COBOL
  2) Natural (Software AG)
Opción [1]:
REG-CLIENTE  [COPYBOOK]  longitud 143
NIV  CAMPO               TIPO          FORMATO           DESDE  HASTA  LONG  OCC  NOTA
01   REG-CLIENTE         grupo                           1      143    143
05     CLI-NUMERO        numerico      9(10)             1      10     10
05     CLI-NOMBRE        alfanumerico  X(30)             11     40     30
05     CLI-SALDO         empaquetado   S9(11)V99 COMP-3  41     47     7
05     CLI-FECHA-ALTA    grupo                           48     55     8
10       CLI-ANIO        numerico      9(4)              48     51     4
10       CLI-MES         numerico      9(2)              52     53     2
10       CLI-DIA         numerico      9(2)              54     55     2
05     CLI-FECHA-NUM     numerico      9(8)              48     55     8          REDEFINES CLI-FECHA-ALTA
05     CLI-CANT-CUENTAS  binario       S9(4) COMP        56     57     2
05     CLI-CUENTAS       grupo                           58     122    13    5
10       CTA-NUMERO      alfanumerico  X(12)             58     69     12
10       CTA-TIPO        alfanumerico  X                 70     70     1
05     CLI-IMPORTE-ED    editado       ZZZ,ZZ9.99-       123    133    11
05     FILLER            alfanumerico  X(10)             134    143    10
Totales: 12 campos, 3 grupos, 38 bytes numéricos, 105 alfanuméricos, 1 REDEFINES, 1 con OCCURS
```

## Objetivo

- Obtener el **diseño de registro** de un copybook COBOL o una data area Natural directo del fuente, con posiciones, largos y totales exactos.
- Es la librería base que usan [recordlayout-web](https://github.com/facundogirardi/recordlayout-web) y otras herramientas de modernización.

## Qué entiende

**COBOL**
- Formato fijo (columnas 7-72, comentarios `*` y `/`, continuaciones `-`) y formato libre (`*>`)
- `PIC` completo: `X`, `A`, `9`, `S`, `V`, `P`, `N`, repeticiones `9(n)` y editados (`Z`, `*`, `.`, `,`, `+`, `-`, `CR`, `DB`, `B`, `0`, `/`)
- `USAGE`: `DISPLAY`, `COMP`/`COMP-4`/`COMP-5`/`BINARY`, `COMP-3`/`PACKED-DECIMAL`, `COMP-1`, `COMP-2`, `INDEX`, `POINTER`, **heredado del grupo**
- `OCCURS n` y `OCCURS m TO n DEPENDING ON` (se usa el máximo), `REDEFINES`, `SIGN ... SEPARATE`, niveles 66, 77 y 88
- Programas completos: secciones `FD`, `WORKING-STORAGE`, `LOCAL-STORAGE` y `LINKAGE`; se detiene en la `PROCEDURE DIVISION`
- `COPY nombre [REPLACING ==a== BY ==b==]`: incluye el copybook si lo encuentra

**Natural**
- `DEFINE DATA` con `LOCAL`, `PARAMETER`, `GLOBAL` e `INDEPENDENT`
- `LOCAL/PARAMETER/GLOBAL USING`: incluye la LDA, PDA o GDA si la encuentra
- Formatos `A`, `U`, `N`, `P`, `I`, `F`, `B`, `L`, `D`, `T`, `C`, con decimales (`N7.2`, `P11,2`) y arrays (`A5/1:10`, `N3/1:5,1:2`)
- Grupos con dimensión (`1 #TABLA (1:10)`), `REDEFINE`, `VIEW OF` (los campos sin formato quedan marcados "formato definido en el DDM"), `DYNAMIC`, `INIT`/`CONST <...>` multilínea
- El formato de **listado del editor de data areas** (`2 #NUMERO   N 10`)

### Tamaños

| Natural | Bytes | COBOL | Bytes |
|---|---|---|---|
| `An` | n | `X(n)` | n |
| `Nn.m` | n+m | `9(n)` DISPLAY | n (+1 con `SIGN SEPARATE`) |
| `Pn.m` | (n+m)/2+1 | `9(n) COMP-3` | n/2+1 |
| `I1/I2/I4` | 1/2/4 | `9(1-4) / 9(5-9) / 9(10-18) COMP` | 2/4/8 |
| `F4/F8` | 4/8 | `COMP-1 / COMP-2` | 4/8 |
| `D` / `T` | 4 / 7 | `N(n)` | 2n |
| `L` / `C` / `Bn` / `Un` | 1 / 2 / n / 2n | editado | posiciones de la máscara |

## Uso

```
recordlayout [opciones] <archivo | ->

  -lang natural|cobol   lenguaje del fuente (si se omite, se pregunta mostrando lo detectado)
  -f json|csv|tabla     formato de salida (por defecto: tabla)
  -o archivo            archivo de salida (con CSV genera además <archivo>_totales.csv)
  -I carpeta            dónde buscar copybooks y data areas (por defecto: la carpeta del archivo)
  -sep ,|;              separador del CSV (";" para Excel en español)
  -expand               despliega cada OCCURS: CLI-CUENTAS(1), CLI-CUENTAS(2)...
  -y                    no preguntar: usar el lenguaje detectado
```

```bash
go install github.com/facundogirardi/recordlayout/cmd/recordlayout@latest

recordlayout -lang natural -f json -o cliente.json testdata/CLIL001.NSL
recordlayout -y -f csv -sep ";" -o movim.csv testdata/MOVIM.cbl   # + movim_totales.csv
```

También hay binarios para Linux, macOS y Windows en [Releases](https://github.com/facundogirardi/recordlayout/releases).

### JSON

```json
{
  "fuente": "CLIL001.NSL",
  "lenguaje": "natural",
  "registros": [
    {
      "registro": "#CLIENTE",
      "seccion": "LOCAL",
      "longitud": 144,
      "totales": { "campos_elementales": 8, "grupos": 2, "bytes_numericos": 44, "por_tipo": [ ... ] },
      "campos": [
        { "nivel": 2, "campo": "#SALDO", "ruta": "#CLIENTE.#SALDO", "tipo": "empaquetado",
          "formato": "P11.2", "desde": 41, "hasta": 47, "longitud": 7, "digitos": 13, "decimales": 2 }
      ]
    }
  ],
  "importados": [],
  "totales": { "registros": 2, "campos_elementales": 9, "grupos": 3, "bytes_totales": 154 }
}
```

## Como librería

```go
rep, err := analyze.Run(source, "", analyze.Library{"CLIENTE": copybook})
doc := export.Build(rep, export.Options{})
```

| Paquete | Función |
|---|---|
| `layout` | modelo común, cálculo de posiciones, REDEFINES, OCCURS y totales |
| `cobol` | parser de copybooks y programas COBOL |
| `natural` | parser de `DEFINE DATA` y data areas |
| `detect` | detección de lenguaje por puntaje |
| `analyze` | detección + parser + resolución de importados |
| `export` | JSON, CSV y tabla |

La versión web, que analiza un programa completo y sus diseños importados, está en [recordlayout-web](https://github.com/facundogirardi/recordlayout-web) ([demo en vivo](https://recordlayout-web-copognmqpa-uc.a.run.app)).

## Por qué Go

El trabajo es liviano (parsear texto), así que Go y Rust rinden prácticamente igual. Go permite compartir esta misma librería con el backend web, compila un binario único sin dependencias para cada plataforma y los tests corren en segundos.

## Cómo levantarlo

Requisito: [Go](https://go.dev/dl/) 1.22 o superior.

```bash
go install github.com/facundogirardi/recordlayout/cmd/recordlayout@latest
recordlayout -y testdata/CLIENTE.cpy
```

Desde el código: `go run ./cmd/recordlayout testdata/CLIENTE.cpy`. También hay binarios en [Releases](https://github.com/facundogirardi/recordlayout/releases).

## Flujo de trabajo con Git

- `main` es la rama estable: siempre compila y pasa los tests.
- Cada cambio se hace en una rama corta que sale de `main`, con un prefijo según el tipo: `feat/`, `fix/`, `docs/` o `chore/`.
- Los commits son chicos y describen qué cambia y por qué (por ejemplo, `fix: redondeo de importes negativos`).
- Se abre un Pull Request contra `main`. GitHub Actions corre `gofmt`, `go vet` y los tests con `-race` y cobertura. Se mergea solo con el CI en verde.

```bash
git switch main && git pull
git switch -c feat/mi-cambio
# cambios + tests; antes de subir, lo mismo que corre el CI:
gofmt -l .          # no tiene que listar nada
go vet ./...
go test -race ./...
git add -A && git commit -m "feat: descripción del cambio"
git push -u origin feat/mi-cambio
gh pr create --fill
```

Para publicar una versión se crea un tag `vX.Y.Z` sobre `main` (`git tag v1.2.0 && git push origin v1.2.0`). El CI compila los binarios para cada sistema operativo y crea el release en GitHub.

## Licencia

MIT

<!-- portfolio:start -->
---

### Más proyectos

Este repo forma parte de mi portfolio de **Go, Cloud (GCP), Python e IA aplicada a la modernización mainframe**.

| Proyecto | Qué hace | Stack |
|---|---|---|
| [legacy2go-ai](https://github.com/facundogirardi/legacy2go-ai) | Traduce Natural, COBOL y JCL a Go idiomático usando Claude | Go · IA |
| [mainframe-mcp](https://github.com/facundogirardi/mainframe-mcp) | Servidor MCP para que agentes de IA analicen JCL de z/OS | Python · MCP |
| [recordlayout-web](https://github.com/facundogirardi/recordlayout-web) | Diseños de registro COBOL/Natural en la web ([demo](https://recordlayout-web-copognmqpa-uc.a.run.app/#ejemplo=MOVIM.cbl)) | Go · TypeScript · Cloud Run |
| [gcp-mainframe-ingest](https://github.com/facundogirardi/gcp-mainframe-ingest) | Pipeline serverless GCS → Eventarc → Cloud Run → BigQuery con Terraform | Go · GCP |
| [go-scraper](https://github.com/facundogirardi/go-scraper) | Crawler concurrente con CLI y versión web en tiempo real ([demo](https://go-scraper-web-copognmqpa-uc.a.run.app)) | Go · TypeScript · Cloud Run |
| [mfconv](https://github.com/facundogirardi/mfconv) | Conversor de archivos mainframe (EBCDIC, COMP-3) a CSV/JSONL | Rust |
| [go-para-natural](https://github.com/facundogirardi/go-para-natural) | Curso de Go para programadores Natural/ADABAS | Go |

[Perfil de GitHub](https://github.com/facundogirardi) · [CV](https://storage.googleapis.com/cv-facundo-2026/CV-Facundo-Girardi.pdf) · [LinkedIn](https://www.linkedin.com/in/facundo-girardi/)
<!-- portfolio:end -->
