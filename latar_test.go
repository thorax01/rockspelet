package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func skriv(t *testing.T, sokvag, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(sokvag), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sokvag, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLaddaLatar(t *testing.T) {
	mapp := filepath.Join(t.TempDir(), "musik")

	// En saknad mapp skapas och är inget fel.
	if latar, _, err := laddaLatar(mapp); err != nil || len(latar) != 0 {
		t.Fatalf("tom mapp: %v %v", latar, err)
	}

	skriv(t, filepath.Join(mapp, "Bandet", "01 - Bandet - Låten.mp3"), "x")
	skriv(t, filepath.Join(mapp, "gammal.wma"), "x")
	latar, rapport, err := laddaLatar(mapp)
	if err != nil || len(latar) != 0 {
		t.Fatalf("en låt utan år ska inte spelas: %v %v", latar, err)
	}
	if r := strings.Join(rapport, "\n"); !strings.Contains(r, "wma") || !strings.Contains(r, "år saknas") {
		t.Fatalf("rapporten: %s", r)
	}

	// Året fylls i för hand, med BOM som i Anteckningar.
	fil := filepath.Join(mapp, latfil)
	data, _ := os.ReadFile(fil)
	for _, vill := range []string{`"artist": "Bandet"`, `"titel": "Låten"`, `"år": 0`} {
		if !strings.Contains(string(data), vill) {
			t.Fatalf("%s saknas i:\n%s", vill, data)
		}
	}
	andrad := "\xef\xbb\xbf" + strings.Replace(string(data), `"år": 0`, `"år": 1983`, 1)
	skriv(t, fil, andrad)
	latar, _, err = laddaLatar(mapp)
	if err != nil || len(latar) != 1 || latar[0].Ar != 1983 {
		t.Fatalf("efter ifyllt år: %+v %v", latar, err)
	}
	if efter, _ := os.ReadFile(fil); string(efter) != andrad {
		t.Fatal("filen skrevs om utan att något var nytt")
	}

	// Ett skrivfel ska ge radnummer och får inte skriva över filen.
	skriv(t, fil, "[\n  {\"fil\": \"a.mp3\",,}\n]")
	skriv(t, filepath.Join(mapp, "ny.mp3"), "x")
	if _, _, err = laddaLatar(mapp); err == nil || !strings.Contains(err.Error(), "rad 2") {
		t.Fatalf("skrivfel: %v", err)
	}
	if efter, _ := os.ReadFile(fil); !strings.Contains(string(efter), ",,") {
		t.Fatal("den trasiga filen skrevs över")
	}
}
