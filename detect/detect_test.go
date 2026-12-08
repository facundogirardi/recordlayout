package detect

import (
	"os"
	"testing"
)

func TestDetect(t *testing.T) {
	tests := []struct {
		file string
		want string
	}{
		{"CLIENTE.cpy", COBOL},
		{"MOVIM.cbl", COBOL},
		{"CLIL001.NSL", Natural},
		{"CLIP001.NSP", Natural},
	}
	for _, tt := range tests {
		b, err := os.ReadFile("../testdata/" + tt.file)
		if err != nil {
			t.Fatal(err)
		}
		got := Detect(string(b))
		if got.Language != tt.want || got.Confidence < 0.8 {
			t.Errorf("%s: %+v, se esperaba %s", tt.file, got, tt.want)
		}
	}
	if got := Detect("hola mundo"); got.Language != Unknown {
		t.Errorf("texto libre: %+v", got)
	}
}
