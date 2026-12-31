package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type testklient struct {
	t    *testing.T
	conn *websocket.Conn
}

func anslut(t *testing.T, srv *httptest.Server, hej string) *testklient {
	t.Helper()
	conn, _, err := websocket.Dial(context.Background(), srv.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	k := &testklient{t, conn}
	k.skicka(hej)
	return k
}

func (k *testklient) skicka(s string) {
	k.t.Helper()
	if err := k.conn.Write(context.Background(), websocket.MessageText, []byte(s)); err != nil {
		k.t.Fatal(err)
	}
}

// vanta läser meddelanden tills villkoret stämmer och ger tillbaka råtexten.
func vanta[T any](k *testklient, villkor func(T) bool) (T, string) {
	k.t.Helper()
	ctx, avbryt := context.WithTimeout(context.Background(), 3*time.Second)
	defer avbryt()
	for {
		_, data, err := k.conn.Read(ctx)
		if err != nil {
			k.t.Fatalf("fick aldrig väntat meddelande: %v", err)
		}
		var v T
		if err := json.Unmarshal(data, &v); err != nil {
			k.t.Fatal(err)
		}
		if villkor(v) {
			return v, string(data)
		}
	}
}

func nyServer(t *testing.T, s *spel) *httptest.Server {
	srv := httptest.NewServer(nyRouter(s))
	t.Cleanup(srv.Close)
	return srv
}

func testspel() *spel { return nyttSpel("http://192.168.0.105:8080/", "", nil) }

func harLage(m mobilLage) bool { return m.Typ == "lage" }
func iFas(fas string) func(mobilLage) bool {
	return func(m mobilLage) bool { return m.Fas == fas }
}
func tvIFas(fas string) func(tvLage) bool {
	return func(l tvLage) bool { return l.Fas == fas }
}

func hejSpelare(namn string) string {
	return fmt.Sprintf(`{"typ":"hej","roll":"spelare","namn":%q}`, namn)
}

const hejTv = `{"typ":"hej","roll":"tv"}`

func (s *spel) rattAr() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lat.Ar
}

func TestBedom(t *testing.T) {
	for _, f := range []struct {
		publik, ar, procent int
		utfall              string
		andring             int
	}{
		{100, 1980, 100, fulltraff, 200},
		{100, 1982, 50, fullsatt, 50},
		{100, 1975, 100, halvfullt, 0},
		{100, 1974, 25, utbuad, -25},
		{100, 1960, 100, utbuad, -90}, // de tio trognaste stannar
		{10, 1960, 100, utbuad, 0},
		{10, 1981, 10, fullsatt, 10}, // minsta insats
	} {
		r := bedom(f.publik, &svar{Ar: f.ar, Procent: f.procent}, 1980)
		if r.Utfall != f.utfall || r.Andring != f.andring {
			t.Errorf("%+v gav %+v", f, r)
		}
	}
	if r := bedom(100, nil, 1980); r.Utfall != installd || r.Andring != 0 {
		t.Errorf("inget svar gav %+v", r)
	}
	for publik, vill := range map[int]string{10: "Källarklubb", 149: "Källarklubb", 150: "Rockklubb", 4000: "Arena", 99999: "Arena"} {
		if fick := scener[scenFor(publik)].Namn; fick != vill {
			t.Errorf("%d i publiken gav %s", publik, fick)
		}
	}
}

func TestHelTurne(t *testing.T) {
	s := testspel()
	srv := nyServer(t, s)
	tv := anslut(t, srv, hejTv)
	a := anslut(t, srv, hejSpelare("Åsa"))
	b := anslut(t, srv, hejSpelare("Bo"))
	al, _ := vanta(a, harLage)
	vanta(b, harLage)

	// Utan ljud på tv:n går det inte att starta.
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)
	a.skicka(`{"typ":"puls"}`)
	vanta(a, func(m mobilLage) bool {
		if m.Fas == fasFraga {
			t.Fatal("startade utan ljud")
		}
		return m.Typ == "puls"
	})
	tv.skicka(`{"typ":"ljudpa"}`)
	vanta(a, func(m mobilLage) bool { return m.LjudPa })
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)

	for runda := 1; runda <= maxRundor; runda++ {
		vanta(a, func(m mobilLage) bool { return m.Fas == fasFraga && m.Runda == runda })
		ar := s.rattAr()
		a.skicka(fmt.Sprintf(`{"typ":"svar","runda":%d,"ar":%d,"procent":10,"klar":true}`, runda, ar))

		// Bo och tv:n får veta att Åsa har låst, men inte vad.
		_, raB := vanta(b, func(m mobilLage) bool { return m.Fas == fasFraga && m.Runda == runda })
		_, raTv := vanta(tv, func(l tvLage) bool {
			return l.Fas == fasFraga && l.Runda == runda && l.Spelare[0].Klar
		})
		if strings.Contains(raB+raTv, fmt.Sprint(ar)) || strings.Contains(raTv, al.Token) {
			t.Fatalf("hemligheter läckte:\n%s\n%s", raB, raTv)
		}
		b.skicka(fmt.Sprintf(`{"typ":"svar","runda":%d,"ar":1901,"procent":100,"klar":true}`, runda))

		l, _ := vanta(tv, tvIFas(fasFacit))
		if l.Facit.Ar != ar || l.Spelare[0].Resultat.Utfall != fulltraff || l.Spelare[1].Resultat.Utfall != utbuad {
			t.Fatalf("fel facit: %+v", l)
		}
		// Två snabba tryck får bara räknas som ett.
		for range 2 {
			a.skicka(fmt.Sprintf(`{"typ":"vidare","fas":"facit","runda":%d}`, runda))
		}
	}

	al, _ = vanta(a, iFas(fasSlut))
	bl, _ := vanta(b, iFas(fasSlut))
	if al.Plats != 1 || bl.Plats != 2 || bl.Publik != minPublik || al.Publik <= startPublik {
		t.Fatalf("fel slut: %+v %+v", al, bl)
	}
	// Tio fullträffar med minsta satsning räcker till folkparken.
	if al.Antal != 2 || !strings.Contains(al.Slut, "folkparken") || !strings.Contains(bl.Slut, "källaren") {
		t.Fatalf("fel sluttext: %+v %+v", al, bl)
	}
	a.skicka(`{"typ":"vidare","fas":"slut","runda":10}`)
	if m, _ := vanta(a, iFas(fasLobby)); m.Publik != startPublik {
		t.Fatalf("publiken nollställdes inte: %d", m.Publik)
	}
}

func TestTidenTarSlut(t *testing.T) {
	s := testspel()
	s.svarstid = 300 * time.Millisecond
	srv := nyServer(t, s)
	tv := anslut(t, srv, hejTv)
	tv.skicka(`{"typ":"ljudpa"}`)
	a := anslut(t, srv, hejSpelare("Åsa"))
	anslutB := anslut(t, srv, hejSpelare("Bo"))
	vanta(anslutB, harLage)
	vanta(a, func(m mobilLage) bool { return m.LjudPa })
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)
	vanta(a, iFas(fasFraga))
	// Åsa hann ställa in men inte låsa, Bo gjorde ingenting.
	a.skicka(fmt.Sprintf(`{"typ":"svar","runda":1,"ar":%d,"procent":50}`, s.rattAr()))
	l, _ := vanta(tv, tvIFas(fasFacit))
	if l.Spelare[0].Resultat.Utfall != fulltraff || l.Spelare[1].Resultat.Utfall != installd {
		t.Fatalf("fel utfall: %+v %+v", l.Spelare[0].Resultat, l.Spelare[1].Resultat)
	}
}

func TestAteranslutningMittISvaret(t *testing.T) {
	s := testspel()
	srv := nyServer(t, s)
	tv := anslut(t, srv, hejTv)
	tv.skicka(`{"typ":"ljudpa"}`)
	a := anslut(t, srv, hejSpelare("Åsa"))
	b := anslut(t, srv, hejSpelare("Bo"))
	vanta(b, harLage)
	al, _ := vanta(a, func(m mobilLage) bool { return m.LjudPa })
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)
	vanta(a, iFas(fasFraga))
	a.skicka(`{"typ":"svar","runda":1,"ar":1970,"procent":25,"klar":true}`)
	vanta(tv, func(l tvLage) bool { return l.Fas == fasFraga && l.Spelare[0].Klar })
	a.conn.CloseNow()
	vanta(tv, func(l tvLage) bool { return !l.Spelare[0].Ansluten })

	a2 := anslut(t, srv, `{"typ":"hej","roll":"spelare","token":"`+al.Token+`"}`)
	m, _ := vanta(a2, harLage)
	if m.Namn != "Åsa" || m.Fas != fasFraga || m.Svar == nil || *m.Svar != (svar{1970, 25, true}) {
		t.Fatalf("svaret följde inte med: %+v", m)
	}

	// Försvinner Bo är alla som är kvar klara, och frågan avgörs.
	b.conn.CloseNow()
	vanta(tv, tvIFas(fasFacit))
}

func TestLjud(t *testing.T) {
	s := testspel()
	srv := nyServer(t, s)
	tv := anslut(t, srv, hejTv)
	tv.skicka(`{"typ":"ljudpa"}`)
	a := anslut(t, srv, hejSpelare("Åsa"))
	vanta(a, func(m mobilLage) bool { return m.LjudPa })
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)
	l, _ := vanta(tv, tvIFas(fasFraga))

	hamta := func(id string) (int, string, int) {
		svar, err := http.Get(srv.URL + "/ljud/" + id)
		if err != nil {
			t.Fatal(err)
		}
		defer svar.Body.Close()
		data, _ := io.ReadAll(svar.Body)
		return svar.StatusCode, svar.Header.Get("Content-Type"), len(data)
	}
	if kod, typ, n := hamta(l.Ljud); kod != 200 || typ != "audio/wav" || n < 100_000 {
		t.Fatalf("ljudet: %d %s %d byte", kod, typ, n)
	}
	if kod, _, _ := hamta("fel"); kod != 404 {
		t.Fatalf("okänt ljud gav %d", kod)
	}

	// Alla låtar är trasiga: tio byten senare är vi tillbaka i lobbyn.
	for range 9 {
		tv.skicka(`{"typ":"ljudfel","ljud":"` + l.Ljud + `"}`)
		gammal := l.Ljud
		l, _ = vanta(tv, func(n tvLage) bool { return n.Ljud != gammal })
		if l.Fas != fasFraga || l.Runda != 1 {
			t.Fatalf("fel läge efter låtbyte: %+v", l)
		}
	}
	tv.skicka(`{"typ":"ljudfel","ljud":"` + l.Ljud + `"}`)
	vanta(tv, tvIFas(fasLobby))
}

func TestKonTarSlutEfterLjudfel(t *testing.T) {
	s := testspel()
	srv := nyServer(t, s)
	tv := anslut(t, srv, hejTv)
	tv.skicka(`{"typ":"ljudpa"}`)
	a := anslut(t, srv, hejSpelare("Åsa"))
	vanta(a, func(m mobilLage) bool { return m.LjudPa })
	a.skicka(`{"typ":"vidare","fas":"lobby","runda":0}`)
	for {
		l, _ := vanta(tv, tvIFas(fasFraga))
		s.mu.Lock()
		kvar := len(s.ko)
		s.mu.Unlock()
		if kvar == 0 {
			break
		}
		tv.skicka(`{"typ":"ljudfel","ljud":"` + l.Ljud + `"}`)
	}
	a.skicka(`{"typ":"svar","runda":1,"ar":1970,"procent":10,"klar":true}`)
	if m, _ := vanta(a, iFas(fasFacit)); m.Rundor != 1 {
		t.Fatalf("knappen ska visa att det var sista låten: %+v", m)
	}
	a.skicka(`{"typ":"vidare","fas":"facit","runda":1}`)
	vanta(a, iFas(fasSlut))
}

func TestNyAnslutningErsatterGammal(t *testing.T) {
	srv := nyServer(t, testspel())
	a := anslut(t, srv, hejSpelare("Kim"))
	l, _ := vanta(a, harLage)
	a2 := anslut(t, srv, `{"typ":"hej","roll":"spelare","token":"`+l.Token+`"}`)
	vanta(a2, harLage)

	ctx, avbryt := context.WithTimeout(context.Background(), 3*time.Second)
	defer avbryt()
	var err error
	for err == nil {
		_, _, err = a.conn.Read(ctx)
	}
	if websocket.CloseStatus(err) != kodErsatt {
		t.Fatalf("den gamla anslutningen skulle stängas med %d, fick %v", kodErsatt, err)
	}
	tv := anslut(t, srv, hejTv)
	vanta(tv, func(l tvLage) bool { return len(l.Spelare) == 1 && l.Spelare[0].Ansluten })
}

func TestNamn(t *testing.T) {
	srv := nyServer(t, testspel())
	a := anslut(t, srv, hejSpelare("  Kim   K "))
	al, _ := vanta(a, harLage)
	if al.Namn != "Kim K" {
		t.Fatalf("namnet städades inte: %q", al.Namn)
	}

	// Upptaget så länge Kim är ansluten, men samma mobil får försöka igen.
	b := anslut(t, srv, hejSpelare("kim k"))
	vanta(b, func(f fel) bool { return f.Typ == "fel" })
	b.skicka(hejSpelare("Lo"))
	vanta(b, func(m mobilLage) bool { return m.Namn == "Lo" })

	// När Kim är borta kan namnet tas över av den som bytt webbläsare.
	tv := anslut(t, srv, hejTv)
	a.conn.CloseNow()
	vanta(tv, func(l tvLage) bool { return !l.Spelare[0].Ansluten })
	c := anslut(t, srv, hejSpelare("Kim K"))
	if l, _ := vanta(c, harLage); l.Token != al.Token {
		t.Fatal("fick en ny spelare i stället för den gamla")
	}
}

func TestSidor(t *testing.T) {
	srv := nyServer(t, testspel())
	for vag, typ := range map[string]string{
		"/": "text/html", "/tv": "text/html", "/qr.png": "image/png",
		"/statisk/tv.js": "javascript", "/statisk/mobil.js": "javascript",
		"/statisk/anslutning.js": "javascript", "/statisk/stil.css": "text/css",
	} {
		svar, err := http.Get(srv.URL + vag)
		if err != nil {
			t.Fatal(err)
		}
		svar.Body.Close()
		if svar.StatusCode != 200 || !strings.Contains(svar.Header.Get("Content-Type"), typ) {
			t.Errorf("%s: %d %s", vag, svar.StatusCode, svar.Header.Get("Content-Type"))
		}
	}
}

func TestValjIP(t *testing.T) {
	a := func(kort, ip string) adress { return adress{kort, net.ParseIP(ip)} }
	for _, f := range []struct {
		namn string
		in   []adress
		vill string
	}{
		{"NordVPN igång", []adress{
			a("Ethernet", "169.254.162.58"), a("NordLynx", "10.5.0.2"),
			a("OpenVPN Data Channel Offload for NordVPN", "10.100.0.2"), a("Wi-Fi", "192.168.0.105"),
		}, "192.168.0.105"},
		{"WSL", []adress{a("vEthernet (WSL)", "192.168.96.1"), a("Wi-Fi", "10.0.0.7")}, "10.0.0.7"},
		{"inget nät", []adress{a("Ethernet", "169.254.1.1")}, ""},
	} {
		if fick := valjIP(f.in); fick != f.vill {
			t.Errorf("%s: fick %q, ville ha %q", f.namn, fick, f.vill)
		}
	}
}
