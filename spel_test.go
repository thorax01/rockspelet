package main

import (
	"context"
	"encoding/json"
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

func nyServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(nyRouter(nyttSpel("http://192.168.0.105:8080/")))
	t.Cleanup(srv.Close)
	return srv
}

func lage(m mobilLage) bool { return m.Typ == "lage" }

func TestTvaSpelareOchAteranslutning(t *testing.T) {
	srv := nyServer(t)
	tv := anslut(t, srv, `{"typ":"hej","roll":"tv"}`)
	a := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"Åsa"}`)
	aLage, _ := vanta(a, lage)
	b := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"Bo"}`)
	vanta(b, lage)

	a.skicka(`{"typ":"tryck"}`)
	a.skicka(`{"typ":"tryck"}`)
	b.skicka(`{"typ":"tryck"}`)
	_, ra := vanta(tv, func(l tvLage) bool {
		return len(l.Spelare) == 2 && l.Spelare[0].Poang == 2 && l.Spelare[1].Poang == 1
	})
	if strings.Contains(ra, aLage.Token) || strings.Contains(ra, "token") {
		t.Fatal("tv:n fick en hemlig token")
	}

	// Mobilen försvinner: spelaren är kvar men markeras som borta.
	a.conn.CloseNow()
	vanta(tv, func(l tvLage) bool { return !l.Spelare[0].Ansluten && l.Spelare[0].Poang == 2 })

	// Samma token ger samma spelare tillbaka.
	a2 := anslut(t, srv, `{"typ":"hej","roll":"spelare","token":"`+aLage.Token+`"}`)
	if l, _ := vanta(a2, lage); l.Poang != 2 || l.Namn != "Åsa" {
		t.Fatalf("fel läge efter återanslutning: %+v", l)
	}
	vanta(tv, func(l tvLage) bool { return len(l.Spelare) == 2 && l.Spelare[0].Ansluten })
}

func TestNyAnslutningErsatterGammal(t *testing.T) {
	srv := nyServer(t)
	a := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"Kim"}`)
	l, _ := vanta(a, lage)
	a2 := anslut(t, srv, `{"typ":"hej","roll":"spelare","token":"`+l.Token+`"}`)
	vanta(a2, lage)

	ctx, avbryt := context.WithTimeout(context.Background(), 3*time.Second)
	defer avbryt()
	if _, _, err := a.conn.Read(ctx); websocket.CloseStatus(err) != kodErsatt {
		t.Fatalf("den gamla anslutningen skulle stängas med %d, fick %v", kodErsatt, err)
	}
	a2.skicka(`{"typ":"tryck"}`)
	vanta(a2, func(m mobilLage) bool { return m.Poang == 1 })

	tv := anslut(t, srv, `{"typ":"hej","roll":"tv"}`)
	vanta(tv, func(l tvLage) bool { return len(l.Spelare) == 1 && l.Spelare[0].Ansluten })
}

func TestNamn(t *testing.T) {
	srv := nyServer(t)
	a := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"  Kim   K "}`)
	if l, _ := vanta(a, lage); l.Namn != "Kim K" {
		t.Fatalf("namnet städades inte: %q", l.Namn)
	}
	a.skicka(`{"typ":"tryck"}`)
	vanta(a, func(m mobilLage) bool { return m.Poang == 1 })

	// Upptaget så länge Kim är ansluten, men samma mobil får försöka igen.
	b := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"kim k"}`)
	vanta(b, func(f fel) bool { return f.Typ == "fel" })
	b.skicka(`{"typ":"hej","roll":"spelare","namn":"Lo"}`)
	vanta(b, func(m mobilLage) bool { return m.Namn == "Lo" })

	// När Kim är borta kan namnet tas över med poängen kvar.
	tv := anslut(t, srv, `{"typ":"hej","roll":"tv"}`)
	a.conn.CloseNow()
	vanta(tv, func(l tvLage) bool { return !l.Spelare[0].Ansluten })
	c := anslut(t, srv, `{"typ":"hej","roll":"spelare","namn":"Kim K"}`)
	if l, _ := vanta(c, lage); l.Poang != 1 {
		t.Fatalf("poängen följde inte med: %+v", l)
	}
}

func TestSidor(t *testing.T) {
	srv := nyServer(t)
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
