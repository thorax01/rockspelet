// Gemensam WebSocket-anslutning som alltid försöker komma tillbaka.
//
// Mobiler fryser sidan när skärmen släcks, och socketen kan då se öppen ut
// fast den är död. Därför skickas en puls när sidan blir synlig igen, och
// svarar inte servern snabbt så ansluter vi på nytt.
function skapaAnslutning({ hej, vidMeddelande, vidStatus }) {
  const ERSATT = 4001;
  let ws = null;
  let slut = false;
  let omstart = 0;
  let vakt = 0;

  function anslut() {
    if (slut) return;
    clearTimeout(omstart);
    clearTimeout(vakt);
    if (ws) {
      ws.onopen = ws.onmessage = ws.onclose = null;
      ws.close();
    }
    const denna = (ws = new WebSocket(`ws://${location.host}/ws`));
    // En anslutning som aldrig blir klar ska inte få hänga. Efter många
    // misslyckade försök väntar Chromium själv upp till 5 sekunder, så gränsen
    // måste ligga en bra bit över det.
    vakt = setTimeout(anslut, 12000);

    denna.onopen = () => {
      clearTimeout(vakt);
      denna.send(JSON.stringify(hej()));
    };
    denna.onmessage = (e) => {
      clearTimeout(vakt);
      vidStatus("ansluten");
      const m = JSON.parse(e.data);
      if (m.typ !== "puls") vidMeddelande(m);
    };
    denna.onclose = (e) => {
      clearTimeout(vakt);
      if (e.code === ERSATT) {
        slut = true;
        vidStatus("ersatt");
        return;
      }
      vidStatus("borta");
      omstart = setTimeout(anslut, 1000);
    };
  }

  function kontrollera() {
    if (slut || document.hidden) return;
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      if (!ws || ws.readyState !== WebSocket.CONNECTING) anslut();
      return;
    }
    ws.send('{"typ":"puls"}');
    clearTimeout(vakt);
    vakt = setTimeout(() => {
      vidStatus("borta");
      anslut();
    }, 2000);
  }

  document.addEventListener("visibilitychange", kontrollera);
  window.addEventListener("pageshow", kontrollera);
  window.addEventListener("online", kontrollera);
  setInterval(kontrollera, 10000);
  anslut();

  return {
    skicka(m) {
      if (!ws || ws.readyState !== WebSocket.OPEN) return false;
      ws.send(JSON.stringify(m));
      return true;
    },
  };
}
