package main

import (
	"bytes"
	"crypto/rand"
	"log"
	mrand "math/rand/v2"
	"net/http"
	"path/filepath"
	"time"
)

// Reglerna för Turnén och Satsa publik. Allt här körs med spel.mu låst,
// utom hanteraLjud som låser själv.

const (
	fasLobby = "lobby"
	fasFraga = "fraga"
	fasFacit = "facit"
	fasSlut  = "slut"

	startPublik = 100
	minPublik   = 10 // de trognaste fansen stannar alltid
	maxRundor   = 10
	minAr       = 1900

	// Så många år fel får man ha för ett fullsatt respektive halvfullt hus.
	fullsattAr  = 2
	halvfulltAr = 5
)

const (
	fulltraff = "fulltraff" // rätt år, dubbel vinst
	fullsatt  = "fullsatt"
	halvfullt = "halvfullt" // varken vinst eller förlust
	utbuad    = "utbuad"
	installd  = "installd" // inget svar
)

type scen struct {
	Namn   string `json:"namn"`
	Publik int    `json:"publik"` // så stor publik krävs
	Slut   string `json:"slut"`   // hur turnén slutade, efter "Du" eller ett namn
}

var scener = []scen{
	{"Källarklubb", 0, "blev kvar i källaren"},
	{"Rockklubb", 150, "tog rockklubben med storm"},
	{"Folkpark", 300, "fick hela folkparken att gunga"},
	{"Konserthus", 700, "sålde slut konserthuset"},
	{"Ishall", 1500, "smälte isen i ishallen"},
	{"Arena", 4000, "fyllde arenan"},
}

type satsning struct {
	Procent int    `json:"procent"`
	Namn    string `json:"namn"`
	Antal   int    `json:"antal"`
}

var satsningar = []satsning{
	{Procent: 10, Namn: "Försiktigt"},
	{Procent: 25, Namn: "Kaxigt"},
	{Procent: 50, Namn: "Stort"},
	{Procent: 100, Namn: "Allt"},
}

type svar struct {
	Ar      int  `json:"ar"`
	Procent int  `json:"procent"`
	Klar    bool `json:"klar"`
}

type resultat struct {
	Utfall  string `json:"utfall"`
	Ar      int    `json:"ar"` // 0 om inget svar
	Sats    int    `json:"sats"`
	Andring int    `json:"andring"`
}

type facit struct {
	Titel  string `json:"titel"`
	Artist string `json:"artist"`
	Ar     int    `json:"ar"`
}

func maxAr() int { return time.Now().Year() }

func scenFor(publik int) int {
	i := len(scener) - 1
	for i > 0 && publik < scener[i].Publik {
		i--
	}
	return i
}

func antalFor(publik, procent int) int {
	return max(minPublik, publik*procent/100)
}

func bedom(publik int, s *svar, ratt int) resultat {
	if s == nil {
		return resultat{Utfall: installd}
	}
	fel := s.Ar - ratt
	if fel < 0 {
		fel = -fel
	}
	r := resultat{Ar: s.Ar, Sats: antalFor(publik, s.Procent)}
	switch {
	case fel == 0:
		r.Utfall, r.Andring = fulltraff, 2*r.Sats
	case fel <= fullsattAr:
		r.Utfall, r.Andring = fullsatt, r.Sats
	case fel <= halvfulltAr:
		r.Utfall = halvfullt
	default:
		r.Utfall, r.Andring = utbuad, -min(r.Sats, publik-minPublik)
	}
	return r
}

// vidare tar spelet till nästa fas. Knappen finns på allas mobiler, så fas och
// runda måste stämma, annars skulle två snabba tryck hoppa över en låt.
func (s *spel) vidare(m inkommande) {
	if m.Fas != s.fas || m.Runda != s.runda {
		return
	}
	switch s.fas {
	case fasLobby:
		if !s.ljudPa() {
			return
		}
		s.rundor = min(maxRundor, len(s.latar))
		if len(s.ko) < s.rundor {
			// Alla låtar ska hinna spelas innan någon kommer tillbaka.
			s.ko = mrand.Perm(len(s.latar))
		}
		s.nyRunda()
	case fasFacit:
		if s.runda >= s.rundor {
			s.fas = fasSlut
			s.ljudID = ""
			break
		}
		s.nyRunda()
	case fasSlut:
		s.fas, s.runda = fasLobby, 0
		var kvar []*spelare
		for _, sp := range s.spelare {
			if sp.k != nil {
				sp.publik, sp.spelningar, sp.svar, sp.resultat = startPublik, nil, nil, nil
				kvar = append(kvar, sp)
			}
		}
		s.spelare = kvar
	default:
		return
	}
	s.sandAlla()
}

func (s *spel) nyRunda() {
	s.runda++
	s.fas = fasFraga
	s.nastaLat()
}

// nastaLat byter låt och startar om klockan för den runda som pågår.
func (s *spel) nastaLat() {
	s.lat = &s.latar[s.ko[0]]
	s.ko = s.ko[1:]
	s.ljudID = rand.Text()
	s.slutar = time.Now().Add(s.svarstid)
	for _, sp := range s.spelare {
		sp.svar, sp.resultat = nil, nil
	}
	// Trasiga filer kan ha förbrukat kön, då blir turnén kortare.
	s.rundor = min(s.rundor, s.runda+len(s.ko))
	id := s.ljudID
	time.AfterFunc(s.svarstid, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fas == fasFraga && s.ljudID == id {
			s.visaFacit()
			s.sandAlla()
		}
	})
}

// taEmotSvar sparar även halvfärdiga svar, så att den som inte hinner låsa
// innan tiden är ute ändå får sitt svar räknat.
func (s *spel) taEmotSvar(sp *spelare, m inkommande) {
	if s.fas != fasFraga || m.Runda != s.runda || (sp.svar != nil && sp.svar.Klar) {
		return
	}
	giltig := false
	for _, x := range satsningar {
		giltig = giltig || x.Procent == m.Procent
	}
	if !giltig || m.Ar < minAr || m.Ar > maxAr() {
		return
	}
	sp.svar = &svar{m.Ar, m.Procent, m.Klar}
	if m.Klar {
		s.kollaAllaKlara()
		s.sandAlla()
	}
}

// kollaAllaKlara avslutar frågan i förtid när alla anslutna har låst.
func (s *spel) kollaAllaKlara() {
	if s.fas != fasFraga {
		return
	}
	klara := 0
	for _, sp := range s.spelare {
		if sp.svar != nil && sp.svar.Klar {
			klara++
		} else if sp.k != nil {
			return
		}
	}
	if klara > 0 {
		s.visaFacit()
	}
}

func (s *spel) visaFacit() {
	s.fas = fasFacit
	for _, sp := range s.spelare {
		r := bedom(sp.publik, sp.svar, s.lat.Ar)
		sp.publik += r.Andring
		sp.resultat = &r
		sp.spelningar = append(sp.spelningar, r.Utfall)
	}
}

// ljudfel kommer från tv:n när en fil inte går att spela. Låten byts då ut.
func (s *spel) ljudfel(id string) {
	if s.fas != fasFraga || id != s.ljudID {
		return
	}
	log.Printf("Kunde inte spela %s, byter låt.", s.lat.Fil)
	if len(s.ko) > 0 {
		s.nastaLat()
	} else if s.runda > 1 {
		s.runda--
		s.fas, s.ljudID = fasSlut, ""
	} else {
		s.fas, s.runda, s.ljudID = fasLobby, 0, ""
	}
	s.sandAlla()
}

func (s *spel) ljudPa() bool {
	for _, pa := range s.tv {
		if pa {
			return true
		}
	}
	return false
}

// hanteraLjud lämnar ut den låt som spelas nu. Adressen är slumpad så att
// varken den eller filnamnet avslöjar svaret.
func (s *spel) hanteraLjud(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	l := s.lat
	ok := s.ljudID != "" && r.PathValue("id") == s.ljudID
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if l.ljud != nil {
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(l.ljud))
		return
	}
	if !filepath.IsLocal(filepath.FromSlash(l.Fil)) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.musik, filepath.FromSlash(l.Fil)))
}
