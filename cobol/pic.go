package cobol

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/facundogirardi/recordlayout/layout"
)

// picInfo es el resultado de analizar una cláusula PICTURE.
type picInfo struct {
	Type     string
	Display  int // posiciones en formato DISPLAY
	Digits   int
	Decimals int
	Signed   bool
}

// expandPic convierte X(3)9(2) en XXX99, respetando los símbolos de dos letras CR y DB.
func expandPic(pic string) ([]string, error) {
	var out []string
	s := strings.ToUpper(pic)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '(':
			j := strings.IndexByte(s[i:], ')')
			if j < 0 || len(out) == 0 {
				return nil, fmt.Errorf("PIC %s: paréntesis mal formado", pic)
			}
			n, err := strconv.Atoi(s[i+1 : i+j])
			if err != nil || n < 1 {
				return nil, fmt.Errorf("PIC %s: repetición inválida", pic)
			}
			last := out[len(out)-1]
			for k := 1; k < n; k++ {
				out = append(out, last)
			}
			i += j
		case strings.HasPrefix(s[i:], "CR"), strings.HasPrefix(s[i:], "DB"):
			out = append(out, s[i:i+2])
			i++
		default:
			out = append(out, string(c))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("PIC vacío")
	}
	return out, nil
}

func analyzePic(pic string) (picInfo, error) {
	symbols, err := expandPic(pic)
	if err != nil {
		return picInfo{}, err
	}
	var (
		info                         picInfo
		alnum, alpha, national, edit bool
		afterPoint                   bool
	)
	for _, sym := range symbols {
		switch sym {
		case "X":
			alnum = true
			info.Display++
		case "A":
			alpha = true
			info.Display++
		case "N", "G":
			national = true
			info.Display += 2
		case "9":
			info.Digits++
			info.Display++
			if afterPoint {
				info.Decimals++
			}
		case "S":
			info.Signed = true
		case "V":
			afterPoint = true
		case "P":
			// posición decimal implícita: no ocupa lugar
		case "Z", "*":
			edit = true
			info.Digits++
			info.Display++
			if afterPoint {
				info.Decimals++
			}
		case ".":
			edit = true
			afterPoint = true
			info.Display++
		case ",", "/", "B", "0", "+", "-", "$", "E":
			edit = true
			info.Display++
		case "CR", "DB":
			edit = true
			info.Display += 2
		default:
			return picInfo{}, fmt.Errorf("PIC %s: símbolo %q no soportado", pic, sym)
		}
	}
	switch {
	case national:
		info.Type = layout.TypeNational
	case (alnum || alpha) && edit:
		info.Type = layout.TypeAlnumEdited
	case alnum:
		info.Type = layout.TypeAlphanumeric
	case alpha:
		info.Type = layout.TypeAlphabetic
	case edit:
		info.Type = layout.TypeEdited
	default:
		info.Type = layout.TypeZoned
	}
	if info.Type != layout.TypeZoned && info.Type != layout.TypeEdited {
		info.Digits, info.Decimals = 0, 0
	}
	return info, nil
}

// normalizeUsage unifica las distintas formas de escribir USAGE.
func normalizeUsage(u string) string {
	switch strings.ToUpper(u) {
	case "COMP", "COMPUTATIONAL", "COMP-4", "COMPUTATIONAL-4", "BINARY", "COMP-5", "COMPUTATIONAL-5":
		return "COMP"
	case "COMP-3", "COMPUTATIONAL-3", "PACKED-DECIMAL":
		return "COMP-3"
	case "COMP-1", "COMPUTATIONAL-1":
		return "COMP-1"
	case "COMP-2", "COMPUTATIONAL-2":
		return "COMP-2"
	case "INDEX", "POINTER":
		return strings.ToUpper(u)
	case "DISPLAY", "NATIONAL":
		return strings.ToUpper(u)
	}
	return ""
}

// elementSize calcula los bytes de un campo elemental según PIC y USAGE.
func elementSize(f *layout.Field, pic string, usage string, signSeparate bool) error {
	switch usage {
	case "COMP-1":
		f.Type, f.Size = layout.TypeFloat, 4
		return nil
	case "COMP-2":
		f.Type, f.Size = layout.TypeFloat, 8
		return nil
	case "INDEX", "POINTER":
		f.Type, f.Size = layout.TypeIndex, 4
		return nil
	}
	if pic == "" {
		return fmt.Errorf("%s: campo elemental sin PIC", f.Name)
	}
	info, err := analyzePic(pic)
	if err != nil {
		return err
	}
	f.Digits, f.Decimals, f.Signed = info.Digits, info.Decimals, info.Signed
	switch usage {
	case "COMP-3":
		if info.Type != layout.TypeZoned {
			return fmt.Errorf("%s: COMP-3 requiere un PIC numérico", f.Name)
		}
		f.Type = layout.TypePacked
		f.Size = info.Digits/2 + 1
	case "COMP":
		if info.Type != layout.TypeZoned {
			return fmt.Errorf("%s: COMP requiere un PIC numérico", f.Name)
		}
		f.Type = layout.TypeBinary
		switch {
		case info.Digits <= 4:
			f.Size = 2
		case info.Digits <= 9:
			f.Size = 4
		case info.Digits <= 18:
			f.Size = 8
		default:
			return fmt.Errorf("%s: COMP admite hasta 18 dígitos", f.Name)
		}
	default:
		f.Type = info.Type
		f.Size = info.Display
		if info.Signed && signSeparate {
			f.Size++
		}
	}
	return nil
}
