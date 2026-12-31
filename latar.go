package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dhowden/tag"
)

const latfil = "latar.json"

// lat är en rad i musik/latar.json.
type lat struct {
	Fil        string  `json:"fil"`
	Titel      string  `json:"titel"`
	Artist     string  `json:"artist"`
	Ar         int     `json:"år"`
	Gitarrist  string  `json:"gitarrist"`
	Version    string  `json:"version"`    // "original" eller "cover"
	Introstart float64 `json:"introstart"` // sekunder in i filen

	// Bara i provläget:
	ledtrad string
	ljud    []byte
}

// Format som Chromium-baserade webbläsare kan spela.
var ljudformat = map[string]bool{
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true,
	".opus": true, ".flac": true, ".wav": true,
}

// laddaLatar läser latar.json, lägger till nya ljudfiler i den och ger tillbaka
// de låtar som går att spela, plus rader att visa för den som startar spelet.
func laddaLatar(mapp string) (spelbara []lat, rapport []string, err error) {
	if err := os.MkdirAll(mapp, 0o755); err != nil {
		return nil, nil, err
	}
	var alla []lat
	sokvag := filepath.Join(mapp, latfil)
	data, err := os.ReadFile(sokvag)
	if err == nil {
		// Anteckningar kan spara med BOM, som json-paketet inte godtar.
		data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
		if err := json.Unmarshal(data, &alla); err != nil {
			return nil, nil, fmt.Errorf("%s har ett skrivfel%s: %w", sokvag, radnummer(data, err), err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}

	kanda := map[string]bool{}
	for _, l := range alla {
		kanda[nyckel(l.Fil)] = true
	}
	finns := map[string]bool{}
	nya := 0
	err = filepath.WalkDir(mapp, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(mapp, p)
		if err != nil {
			return err
		}
		if !ljudformat[strings.ToLower(filepath.Ext(p))] {
			if strings.EqualFold(filepath.Ext(p), ".wma") {
				rapport = append(rapport, "Kan inte spelas (wma): "+rel)
			}
			return nil
		}
		finns[nyckel(rel)] = true
		if !kanda[nyckel(rel)] {
			alla = append(alla, gissaLat(p, filepath.ToSlash(rel)))
			nya++
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if nya > 0 {
		if err := sparaLatar(sokvag, alla); err != nil {
			return nil, nil, err
		}
		rapport = append(rapport, fmt.Sprintf(
			"%d nya låtar lades till i %s. Kontrollera årtalen, de kan gälla en samling eller nyutgåva.", nya, sokvag))
	}

	for _, l := range alla {
		switch {
		case !finns[nyckel(l.Fil)]:
			rapport = append(rapport, "Filen saknas: "+l.Fil)
		case l.Titel == "" || l.Artist == "" || l.Ar < minAr || l.Ar > maxAr():
			rapport = append(rapport, "Titel, artist eller år saknas: "+l.Fil)
		default:
			spelbara = append(spelbara, l)
		}
	}
	return spelbara, rapport, nil
}

// nyckel gör att "Queen\A.mp3" och "queen/a.mp3" räknas som samma fil.
func nyckel(fil string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(filepath.FromSlash(fil))))
}

func radnummer(data []byte, err error) string {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	var pos int64
	switch {
	case errors.As(err, &syntax):
		pos = syntax.Offset
	case errors.As(err, &typ):
		pos = typ.Offset
	default:
		return ""
	}
	pos = min(max(pos, 0), int64(len(data)))
	return fmt.Sprintf(" på rad %d", 1+bytes.Count(data[:pos], []byte("\n")))
}

// sparaLatar skriver till en ny fil först, så att en avbruten skrivning aldrig
// förstör den gamla låtlistan.
func sparaLatar(sokvag string, alla []lat) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(alla); err != nil {
		return err
	}
	tmp := sokvag + ".ny"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, sokvag)
}

var sparnummer = regexp.MustCompile(`^\d{1,3}\s*[.\-]\s+`)

// gissaLat fyller i så mycket som går från filens taggar och namn.
func gissaLat(sokvag, rel string) lat {
	l := lat{Fil: rel, Version: "original"}
	l.Titel, l.Artist, l.Ar = lasTaggar(sokvag)
	if l.Titel == "" || l.Artist == "" {
		namn := strings.TrimSuffix(filepath.Base(sokvag), filepath.Ext(sokvag))
		namn = sparnummer.ReplaceAllString(namn, "")
		artist, titel, delat := strings.Cut(namn, " - ")
		if !delat {
			artist, titel = "", namn
		}
		if l.Titel == "" {
			l.Titel = strings.TrimSpace(titel)
		}
		if l.Artist == "" {
			l.Artist = strings.TrimSpace(artist)
		}
	}
	return l
}

func lasTaggar(sokvag string) (titel, artist string, ar int) {
	// En trasig fil får inte stoppa hela spelet.
	defer func() { _ = recover() }()
	f, err := os.Open(sokvag)
	if err != nil {
		return
	}
	defer f.Close()
	m, err := tag.ReadFrom(f)
	if err != nil {
		return
	}
	return strings.TrimSpace(m.Title()), strings.TrimSpace(m.Artist()), m.Year()
}
