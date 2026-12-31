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
	id    int    // publikt, visas för tv:n
	token string // hemligt, känns bara till av spelarens egen mobil
	namn  string
	poang int
	k     *klient // nil när mobilen inte är ansluten
}

// klient är en WebSocket-anslutning, antingen en tv eller en mobil.
type klient struct {
	conn *websocket.Conn
	ut   chan []byte
	sp   *spelare // nil för tv
}

type spel struct {
	mobilURL string

	mu      sync.Mutex
	spelare []*spelare // i den ordning de gick med
	tv      map[*klient]bool
}

func nyttSpel(mobilURL string) *spel {
	return &spel{mobilURL: mobilURL, tv: map[*klient]bool{}}
}

// Meddelanden från klienterna.
type inkommande struct {
	Typ   string `json:"typ"`  // "hej", "tryck" eller "puls"
	Roll  string `json:"roll"` // "tv" eller "spelare", bara i "hej"
	Token string `json:"token"`
	Namn  string `json:"namn"`
}

// Meddelanden till klienterna.
type tvLage struct {
	Typ     string      `json:"typ"`
	URL     string      `json:"url"`
	Spelare []tvSpelare `json:"spelare"`
}

type tvSpelare struct {
	ID       int    `json:"id"`
	Namn     string `json:"namn"`
	Poang    int    `json:"poang"`
	Ansluten bool   `json:"ansluten"`
}

type mobilLage struct {
	Typ   string `json:"typ"`
	Token string `json:"token"`
	Namn  string `json:"namn"`
	Poang int    `json:"poang"`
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

	switch m.Typ {
	case "puls":
		k.sand(puls{"puls"})
	case "hej":
		if k.sp != nil || s.tv[k] {
			return
		}
		if m.Roll == "tv" {
			s.tv[k] = true
			k.sand(s.tvLage())
			return
		}
		s.anslutSpelare(k, m)
	case "tryck":
		if k.sp == nil || k.sp.k != k {
			return
		}
		k.sp.poang++
		s.meddela(k.sp)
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
		// Ett ledigt namn som redan finns tas över med poängen kvar. Det
		// räddar den som bytt webbläsare och därmed tappat sin token.
		if sp == nil {
			sp = &spelare{id: len(s.spelare) + 1, token: rand.Text(), namn: namn}
			s.spelare = append(s.spelare, sp)
		}
	}
	if gammal := sp.k; gammal != nil {
		// Close väntar på svar från andra sidan, så den får inte hålla låset.
		go gammal.conn.Close(kodErsatt, "ersatt")
	}
	sp.k = k
	k.sp = sp
	s.meddela(sp)
}

func (s *spel) kopplaFran(k *klient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tv, k)
	// En ersatt anslutning får inte koppla från den nya.
	if k.sp != nil && k.sp.k == k {
		k.sp.k = nil
		s.meddela(k.sp)
	}
}

// meddela skickar nytt läge till tv:n och till den spelare som ändrats.
func (s *spel) meddela(sp *spelare) {
	if sp.k != nil {
		sp.k.sand(mobilLage{"lage", sp.token, sp.namn, sp.poang})
	}
	lage := s.tvLage()
	for tv := range s.tv {
		tv.sand(lage)
	}
}

func (s *spel) tvLage() tvLage {
	l := tvLage{Typ: "lage", URL: s.mobilURL, Spelare: []tvSpelare{}}
	for _, sp := range s.spelare {
		l.Spelare = append(l.Spelare, tvSpelare{sp.id, sp.namn, sp.poang, sp.k != nil})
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
