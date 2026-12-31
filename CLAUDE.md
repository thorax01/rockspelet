# Rockspelet (arbetsnamn)

Ett eget musikspel för flera personer i samma rum. **Svara alltid på svenska.**
Löst inspirerat av Hitster men får inte vara ett plagiat: eget namn, egen
grafik, egna regler.

## Så spelas det
- Tv:n visar spelplanen och spelar musiken. Den är en webbsida som öppnas på
  pc:n och castas till en äldre Chromecast. Användaren har inte Chrome, utan
  Comet (standard) och Edge.
- Spelarna skannar en QR-kod på tv:n och använder mobilens webbläsare som
  handkontroll (Android och iPhone, ingen installation, samma wifi).
- Hemliga val visas bara på den egna mobilen.

## Spelidé
- **Turnén:** man bygger en turné från källarklubb till arena. Rätt svar ger
  publik, fel svar ger utbuade spelningar.
- **Satsa publik:** ju säkrare man är, desto mer kan man riskera.
- **Riffduell:** bara introt spelas, först att trycka får svara.
- **Kaoskort:** Strömavbrott, Trummisen har slutat, Extranummer.
- **Frågor:** årtal, vem spelar gitarr, vilken låt kom först, original eller cover.
- **Känsla:** förstärkarrattar, slitna konsertaffischer, publikljud som växer
  när det går bra.

## Teknik
- Server i Go på användarens Windows-pc, WebSocket till tv och mobiler.
  Servern äger allt speltillstånd, klienterna visar bara.
- Ren HTML/CSS/JavaScript i klienterna, inget tungt ramverk.
- En spelare vars skärm slocknat ska kunna återansluta med poängen kvar.
- Musiken är användarens egna ljudfiler i mappen `musik/`, med låtdata i
  `musik/latar.json` (titel, artist, år, gitarrist, original/cover, introstart).
- `musik/` ska ligga i `.gitignore` och får **aldrig** hamna på GitHub.

## Ordning
1. Minitest: QR-kod på tv-sidan, två mobiler ansluter, en knapp ger poäng på
   tv:n. Hjälp med Windows-brandväggen.
2. Enkel spelbar version: Turnén + Satsa publik, 20-30 låtar.
3. Riffduell, kaoskort och fler frågetyper.
4. Grafik, ljud och känsla.

**Stanna efter varje steg** så att användaren får provspela. Gör **en
git-commit per steg**.
