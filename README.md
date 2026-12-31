# Rockspelet (arbetsnamn)

Musikspel för flera personer i samma rum. Tv:n visar spelet, mobilerna är
handkontroller. Just nu finns steg 1: ett minitest av anslutningen.

## Första gången
1. Installera Go från <https://go.dev/dl/>.
2. Dubbelklicka på `brandvagg.cmd` och svara Ja när Windows frågar. Det öppnar
   port 8080 för mobiler på samma hemmanät, inget annat. Ångra med
   `brandvagg.cmd -TaBort`.

## Spela
1. Dubbelklicka på `starta.cmd`. Tv-sidan öppnas i din vanliga webbläsare.
2. Casta fliken till Chromecasten. Saknar webbläsaren den funktionen,
   öppna <http://localhost:8080/tv> i Edge: menyn ... > Fler verktyg >
   Casta media till enhet.
3. Skanna QR-koden med mobilen, skriv ett namn och tryck på knappen.

Avsluta med Ctrl+C i det svarta fönstret. Poängen nollställs då.

## Om mobilen inte kommer fram
- **Vpn:** ett vpn på datorn eller mobilen kan blockera det lokala nätet. Pausa
  det, eller tillåt lokalt nätverk (LAN) i vpn-programmets inställningar.
- **Wifi:** mobilen ska vara på samma wifi som datorn, inte gästnät eller mobildata.
- **Fel adress under QR-koden:** starta med `starta.cmd -ip 192.168.0.105`
  (din egen adress på wifi).
- **Brandvägg:** kör `brandvagg.cmd` igen. Har du ett annat antivirusprogram kan
  det ha en egen brandvägg.

## För utveckling
`go test ./...` kör testerna. Filerna i `webb/` byggs in i programmet, så
starta om med `starta.cmd` efter en ändring.
