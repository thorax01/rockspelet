package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	maxNamn       = 16
	pingIntervall = 5 * time.Second
	pingTimeout   = 5 * time.Second

	// Stängningskod: spelaren har anslutit från en annan flik eller mobil.
	// Klienten ska då inte försöka återansluta.
	kodErsatt = websocket.StatusCode(4001)
)

// spelare finns kvar i spelet även när mobilen tappat kontakten.
type spelare struct {
	id         int    // publikt, visas för tv:n
	token      string // hemligt, känns bara till av spelarens egen mobil
	namn       string
	publik     int
	spelningar []string // utfallet av varje spelning hittills
	svar       *svar    // hemligt tills facit visas
	resultat   *resultat
	k          *klient // nil när mobilen inte är ansluten
}

// klient är en WebSocket-anslutning, antingen en tv eller en mobil.
type klient struct {
	conn *websocket.Conn
	ut   chan []byte
	sp   *spelare // nil för tv
}

type spel struct {
	mobilURL string
	musik    string // mappen med ljudfiler
	latar    []lat
	demo     bool
	svarstid time.Duration

	mu      sync.Mutex
	spelare []*spelare // i den ordning de gick med
	nastaID int
	tv      map[*klient]bool // värdet är om ljudet är påslaget

	fas    string
	runda  int // 1 är den första
	rundor int
	ko     []int // låtar som inte spelats än, som index i latar
	lat    *lat
	ljudID string // tomt när ingen musik ska spelas
	slutar time.Time
}

func nyttSpel(mobilURL, musik string, latar []lat) *spel {
	s := &spel{
		mobilURL: mobilURL, musik: musik, latar: latar, svarstid: 60 * time.Second,
		tv: map[*klient]bool{}, fas: fasLobby,
	}
	if len(latar) == 0 {
		s.latar, s.demo = demolatar(), true
	}
	return s
}

// Meddelanden från klienterna.
type inkommande struct {
	Typ   string `json:"typ"`
	Roll  string `json:"roll"` // "tv" eller "spelare", bara i "hej"
	Token string `json:"token"`
	Namn  string `json:"namn"`

	Fas     string `json:"fas"`     // "vidare"
	Runda   int    `json:"runda"`   // "vidare" och "svar"
	Ar      int    `json:"ar"`      // "svar"
	Procent int    `json:"procent"` // "svar"
	Klar    bool   `json:"klar"`    // "svar"
	Ljud    string `json:"ljud"`    // "ljudfel"
}

// lage är det som både tv och mobiler får veta.
type lage struct {
	Typ    string `json:"typ"`
	Fas    string `json:"fas"`
	Runda  int    `json:"runda"`
	Rundor int    `json:"rundor"`
	KvarMs int64  `json:"kvarMs"`
	LjudPa bool   `json:"ljudPa"`
	Facit  *facit `json:"facit"` // nil tills frågan är avgjord
}

type tvLage struct {
	lage
	URL     string      `json:"url"`
	Demo    bool        `json:"demo"`
	Ledtrad string      `json:"ledtrad"`
	Ljud    string      `json:"ljud"`
	Start   float64     `json:"start"`
	Scener  []scen      `json:"scener"`
	Spelare []tvSpelare `json:"spelare"`
}

type tvSpelare struct {
	ID         int       `json:"id"`
	Namn       string    `json:"namn"`
	Publik     int       `json:"publik"`
	Scen       int       `json:"scen"`
	Ansluten   bool      `json:"ansluten"`
	Klar       bool      `json:"klar"`
	Spelningar []string  `json:"spelningar"`
	Resultat   *resultat `json:"resultat"`
}

type mobilLage struct {
	lage
	Token      string     `json:"token"`
	Namn       string     `json:"namn"`
	Publik     int        `json:"publik"`
	Scen       string     `json:"scen"`
	Slut       string     `json:"slut"`
	Plats      int        `json:"plats"`
	Antal      int        `json:"antal"` // spelare med i turnén
	Satsningar []satsning `json:"satsningar"`
	MaxAr      int        `json:"maxAr"`
	Svar       *svar      `json:"svar"`
	Resultat   *resultat  `json:"resultat"`
}

type fel struct {
	Typ  string `json:"typ"`
	Text string `json:"text"`
}

type puls struct {
	Typ string `json:"typ"`
}

func (s *spel) hanteraWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept har redan svarat
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4096)

	ctx, avbryt := context.WithCancel(r.Context())
	defer avbryt()
	k := &klient{conn: conn, ut: make(chan []byte, 32)}
	go k.skriv(ctx)
	go k.pinga(ctx)
	defer s.kopplaFran(k)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var m inkommande
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		s.hantera(k, m)
	}
}

func (k *klient) skriv(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-k.ut:
			skrivCtx, avbryt := context.WithTimeout(ctx, pingTimeout)
			err := k.conn.Write(skrivCtx, websocket.MessageText, data)
			avbryt()
			if err != nil {
				k.conn.CloseNow()
				return
			}
		}
	}
}

// pinga upptäcker mobiler som försvunnit utan att säga hej då, vilket är det
// normala när skärmen slocknar.
func (k *klient) pinga(ctx context.Context) {
	t := time.NewTicker(pingIntervall)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pingCtx, avbryt := context.WithTimeout(ctx, pingTimeout)
			err := k.conn.Ping(pingCtx)
			avbryt()
			if err != nil {
				k.conn.CloseNow()
				return
			}
		}
	}
}

// sand köar ett meddelande utan att någonsin blockera spelet.
func (k *klient) sand(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Println("json:", err)
		return
	}
	select {
	case k.ut <- data:
	default:
		// Klienten hänger inte med. Den får återansluta och hämta läget på nytt.
		k.conn.CloseNow()
	}
}

func (s *spel) hantera(k *klient, m inkommande) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if m.Typ == "puls" {
		k.sand(puls{"puls"})
		return
	}
	if _, arTv := s.tv[k]; arTv {
		switch m.Typ {
		case "ljudpa":
			s.tv[k] = true
			s.sandAlla()
		case "ljudfel":
			s.ljudfel(m.Ljud)
		}
		return
	}
	if k.sp == nil {
		if m.Typ == "hej" && m.Roll == "tv" {
			s.tv[k] = false
			k.sand(s.tvLage())
		} else if m.Typ == "hej" {
			s.anslutSpelare(k, m)
		}
		return
	}
	if k.sp.k != k {
		return // ersatt av en nyare anslutning
	}
	switch m.Typ {
	case "vidare":
		s.vidare(m)
	case "svar":
		s.taEmotSvar(k.sp, m)
	}
}

func (s *spel) anslutSpelare(k *klient, m inkommande) {
	sp := s.hittaToken(m.Token)
	if sp == nil {
		namn := stadaNamn(m.Namn)
		if namn == "" {
			k.sand(fel{"fel", "Skriv ett namn först."})
			return
		}
		sp = s.hittaNamn(namn)
		if sp != nil && sp.k != nil {
			k.sand(fel{"fel", "Namnet är upptaget. Välj ett annat."})
			return
		}
		// Ett ledigt namn som redan finns tas över med publiken kvar. Det
		// räddar den som bytt webbläsare och därmed tappat sin token.
		if sp == nil {
			s.nastaID++
			sp = &spelare{id: s.nastaID, token: rand.Text(), namn: namn, publik: startPublik}
			s.spelare = append(s.spelare, sp)
		}
	}
	if gammal := sp.k; gammal != nil {
		// Close väntar på svar från andra sidan, så den får inte hålla låset.
		go gammal.conn.Close(kodErsatt, "ersatt")
	}
	sp.k = k
	k.sp = sp
	s.sandAlla()
}

func (s *spel) kopplaFran(k *klient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tv, k)
	// En ersatt anslutning får inte koppla från den nya.
	if k.sp != nil && k.sp.k == k {
		k.sp.k = nil
		s.kollaAllaKlara()
	}
	s.sandAlla()
}

// sandAlla skickar hela läget till alla, var och en med bara det den får se.
func (s *spel) sandAlla() {
	tv := s.tvLage()
	for k := range s.tv {
		k.sand(tv)
	}
	for _, sp := range s.spelare {
		if sp.k != nil {
			sp.k.sand(s.mobilLage(sp))
		}
	}
}

func (s *spel) gemensamt() lage {
	l := lage{Typ: "lage", Fas: s.fas, Runda: s.runda, Rundor: s.rundor, LjudPa: s.ljudPa()}
	switch s.fas {
	case fasFraga:
		l.KvarMs = max(0, time.Until(s.slutar).Milliseconds())
	case fasFacit:
		l.Facit = &facit{s.lat.Titel, s.lat.Artist, s.lat.Ar}
	}
	return l
}

func (s *spel) tvLage() tvLage {
	l := tvLage{lage: s.gemensamt(), URL: s.mobilURL, Demo: s.demo, Scener: scener, Spelare: []tvSpelare{}}
	if s.ljudID != "" {
		l.Ljud, l.Start, l.Ledtrad = s.ljudID, s.lat.Introstart, s.lat.ledtrad
	}
	for _, sp := range s.spelare {
		t := tvSpelare{
			ID: sp.id, Namn: sp.namn, Publik: sp.publik, Scen: scenFor(sp.publik), Ansluten: sp.k != nil,
			Klar: sp.svar != nil && sp.svar.Klar, Spelningar: append([]string{}, sp.spelningar...),
		}
		if s.fas == fasFacit {
			t.Resultat = sp.resultat
		}
		l.Spelare = append(l.Spelare, t)
	}
	return l
}

func (s *spel) mobilLage(sp *spelare) mobilLage {
	l := mobilLage{
		lage: s.gemensamt(), Token: sp.token, Namn: sp.namn, Publik: sp.publik,
		Scen: scener[scenFor(sp.publik)].Namn, Slut: scener[scenFor(sp.publik)].Slut,
		Plats: 1, Antal: len(s.spelare), MaxAr: maxAr(), Svar: sp.svar,
	}
	if s.fas == fasFacit {
		l.Resultat = sp.resultat
	}
	for _, x := range satsningar {
		x.Antal = antalFor(sp.publik, x.Procent)
		l.Satsningar = append(l.Satsningar, x)
	}
	for _, annan := range s.spelare {
		if annan.publik > sp.publik {
			l.Plats++
		}
	}
	return l
}
func (s *spel) hittaToken(token string) *spelare {
	if token == "" {
		return nil
	}
	for _, sp := range s.spelare {
		if sp.token == token {
			return sp
		}
	}
	return nil
}

func (s *spel) hittaNamn(namn string) *spelare {
	for _, sp := range s.spelare {
		if strings.EqualFold(sp.namn, namn) {
			return sp
		}
	}
	return nil
}

func stadaNamn(namn string) string {
	r := []rune(strings.Join(strings.Fields(namn), " "))
	if len(r) > maxNamn {
		r = r[:maxNamn]
	}
	return strings.TrimSpace(string(r))
}
