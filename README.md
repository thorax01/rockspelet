# Rockspelet (arbetsnamn)

Musikspel för flera personer i samma rum. Tv:n visar spelet och spelar musiken,
mobilerna är handkontroller. Just nu finns Turnén och Satsa publik.

## Första gången
1. Installera Go från <https://go.dev/dl/>.
2. Dubbelklicka på `brandvagg.cmd` och svara Ja när Windows frågar. Det öppnar
   port 8080 för mobiler på samma hemmanät, inget annat. Ångra med
   `brandvagg.cmd -TaBort`.

## Spela
1. Dubbelklicka på `starta.cmd`. Tv-sidan öppnas i din vanliga webbläsare.
2. Klicka på den gula knappen på tv-sidan för att slå på ljudet.
3. Casta fliken till Chromecasten. Saknar webbläsaren den funktionen,
   öppna <http://localhost:8080/tv> i Edge: menyn ... > Fler verktyg >
   Casta media till enhet.
4. Skanna QR-koden med mobilen, skriv ett namn och starta turnén.

Avsluta med Ctrl+C i det svarta fönstret. Publiken nollställs då.

## Regler
Alla börjar i källarklubben med 100 i publiken. En turné är tio låtar. Gissa
vilket år låten kom och satsa 10, 25, 50 eller 100 procent av din publik. Du
har 60 sekunder, men frågan avgörs direkt när alla har låst.

| Så nära | Utfall | Publik |
|---|---|---|
| Rätt år | Fullträff | + dubbla satsningen |
| 1–2 år fel | Fullsatt | + satsningen |
| 3–5 år fel | Halvfullt | oförändrad |
| Mer än 5 år fel | Utbuad | − satsningen |
| Inget svar | Inställt | oförändrad |

De tio trognaste fansen stannar alltid. Scenerna är Källarklubb, Rockklubb
(150), Folkpark (300), Konserthus (700), Ishall (1 500) och Arena (4 000).
Störst publik efter sista låten vinner.

## Dina låtar
Lägg ljudfiler i mappen `musik/`, gärna i undermappar, och starta om spelet.
Mp3, m4a, aac, ogg, opus, flac och wav fungerar, men inte wma. Nya filer läggs
till i `musik/latar.json` med det som går att läsa ur filen eller ur ett namn
som `Artist - Titel.mp3`.

**Kontrollera årtalen i `latar.json`.** Året i en fil gäller ofta en samling
eller nyutgåva och inte när låten först kom. En låt utan år, titel eller artist
spelas inte. `introstart` är antalet sekunder in i filen där musiken ska börja.
`gitarrist` och `version` (`original` eller `cover`) används i senare frågor.

Hela `musik/` är undantagen från git. Är mappen tom startar ett provläge med
påhittade band.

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
starta om med `starta.cmd` efter en ändring. Reglerna finns i `turne.go`.
