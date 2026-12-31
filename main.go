// Rockspelet: servern som äger allt speltillstånd. Tv:n och mobilerna är bara
// webbsidor som visar det servern skickar.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os/exec"
	"strconv"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed webb
var webbfiler embed.FS

func main() {
	port := flag.Int("port", 8080, "porten som servern lyssnar på")
	ip := flag.String("ip", "", "datorns adress på wifi, om servern gissar fel")
	lyssna := flag.String("lyssna", "", "adress att lyssna på (tomt = alla)")
	oppna := flag.Bool("oppna", false, "öppna tv-sidan i standardwebbläsaren vid start")
	musik := flag.String("musik", "musik", "mappen med ljudfiler och latar.json")
	flag.Parse()

	if *ip == "" {
		*ip = valjIP(hittaAdresser())
	}
	if *ip == "" {
		log.Fatal("Hittade ingen nätverksadress. Är datorn ansluten till wifi? Du kan ange den själv med -ip.")
	}
	portText := strconv.Itoa(*port)
	mobilURL := "http://" + net.JoinHostPort(*ip, portText) + "/"
	tvURL := "http://localhost:" + portText + "/tv"

	// Vi lyssnar innan något skrivs ut, så att "startad" verkligen stämmer.
	l, err := net.Listen("tcp", net.JoinHostPort(*lyssna, portText))
	if err != nil {
		log.Fatalf("Kunde inte öppna port %d. Är spelet redan igång i ett annat fönster?\n%v", *port, err)
	}

	latar, rapport, err := laddaLatar(*musik)
	if err != nil {
		log.Fatal(err)
	}
	for _, rad := range rapport {
		fmt.Println(rad)
	}
	if len(latar) == 0 {
		fmt.Println("Inga spelbara låtar i mappen musik, så spelet startar i provläge.")
	} else {
		fmt.Printf("%d låtar redo.\n", len(latar))
	}

	fmt.Println("Rockspelet är igång!")
	fmt.Println("  Tv-sidan:  ", tvURL)
	fmt.Println("  Mobilerna: ", mobilURL)
	fmt.Println("Avsluta med Ctrl+C.")

	// Start väntar inte på webbläsaren, så spelet svarar även om den krånglar.
	if *oppna {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", tvURL).Start(); err != nil {
			fmt.Println("Kunde inte öppna webbläsaren. Öppna tv-sidan själv.")
		}
	}
	log.Fatal(http.Serve(l, nyRouter(nyttSpel(mobilURL, *musik, latar))))
}

func nyRouter(s *spel) http.Handler {
	filer, err := fs.Sub(webbfiler, "webb")
	if err != nil {
		panic(err)
	}
	sida := func(namn string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, filer, namn)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", sida("mobil.html"))
	mux.HandleFunc("GET /tv", sida("tv.html"))
	mux.Handle("GET /statisk/", http.FileServerFS(filer))
	mux.HandleFunc("GET /ws", s.hanteraWS)
	mux.HandleFunc("GET /ljud/{id}", s.hanteraLjud)
	mux.HandleFunc("GET /qr.png", func(w http.ResponseWriter, r *http.Request) {
		png, err := qrcode.Encode(s.mobilURL, qrcode.Medium, 640)
		if err != nil {
			http.Error(w, "kunde inte skapa QR-koden", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mobilerna ska aldrig köra en gammal version av sidan.
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
