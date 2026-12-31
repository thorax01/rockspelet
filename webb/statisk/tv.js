const $ = (id) => document.getElementById(id);
const tal = (n) => n.toLocaleString("sv-SE");

const UTFALL = {
  fulltraff: "Fullträff!",
  fullsatt: "Fullsatt",
  halvfullt: "Halvfullt",
  utbuad: "Utbuad",
  installd: "Inställt",
};

const lista = $("spelare");
const ljud = $("ljud");
const rader = new Map(); // spelar-id -> element
let slutar = 0;
let ljudPa = false; // webbläsaren kräver ett klick innan den spelar ljud
let spelas = "";

function el(tagg, klass, text = "") {
  const e = document.createElement(tagg);
  e.className = klass;
  e.textContent = text;
  return e;
}

function nyRad(id, scener) {
  const li = document.createElement("li");
  const namn = el("span", "namn");
  const vag = el("span", "vag");
  for (const s of scener) vag.append(el("span", "stopp", s.namn));
  const logg = el("span", "logg");
  const utfall = el("span", "utfall");
  const poang = el("span", "siffra");
  li.append(namn, vag, logg, utfall, poang);
  const rad = { li, namn, vag, logg, utfall, poang, senast: null };
  rader.set(id, rad);
  return rad;
}

function visaSpelare(m) {
  const kvar = new Set(m.spelare.map((s) => s.id));
  for (const [id, rad] of rader) {
    if (!kvar.has(id)) {
      rad.li.remove();
      rader.delete(id);
    }
  }

  // Under spelets gång ligger alla kvar på sin plats, först på slutet rangordnas de.
  const ordning = [...m.spelare];
  if (m.fas === "slut") ordning.sort((a, b) => b.publik - a.publik);

  ordning.forEach((s, i) => {
    const rad = rader.get(s.id) || nyRad(s.id, m.scener);
    if (lista.children[i] !== rad.li) lista.insertBefore(rad.li, lista.children[i] || null);
    rad.namn.textContent = s.namn;
    rad.poang.textContent = tal(s.publik);
    rad.li.className = [
      s.ansluten ? "" : "borta",
      m.fas === "fraga" && s.klar ? "klar" : "",
      s.resultat ? s.resultat.utfall : "",
    ].join(" ").trim();

    [...rad.vag.children].forEach((stopp, n) => {
      stopp.classList.toggle("natt", n <= s.scen);
      stopp.classList.toggle("har", n === s.scen);
    });
    rad.logg.replaceChildren(...s.spelningar.map((u) => {
      const prick = el("i", u);
      prick.title = UTFALL[u];
      return prick;
    }));

    if (s.resultat) {
      const r = s.resultat;
      const andring = r.andring ? ` ${r.andring > 0 ? "+" : "−"}${tal(Math.abs(r.andring))}` : "";
      rad.utfall.textContent = `${r.ar || "–"} · ${UTFALL[r.utfall]}${andring}`;
    } else {
      rad.utfall.textContent = m.fas === "fraga" ? (s.klar ? "Låst" : "Funderar…") : "";
    }

    if (rad.senast !== null && s.publik !== rad.senast) {
      rad.poang.animate(
        [{ transform: "scale(1.5)" }, { transform: "scale(1)" }],
        { duration: 500, easing: "ease-out" }
      );
    }
    rad.senast = s.publik;
  });
}

function visaAffisch(m) {
  let rubrik = "";
  let under = "";
  if (m.fas === "lobby") {
    rubrik = m.spelare.length ? "Bandet samlas" : "Väntar på bandet…";
    under = m.spelare.length ? "Starta turnén på mobilen när alla är med" : "Från källarklubb till arena";
    if (m.demo) under += ". Provläge med påhittade band, lägg dina låtar i mappen musik.";
  } else if (m.fas === "fraga") {
    rubrik = "Vilket år kom låten?";
    under = m.ledtrad ? `Ledtråd: ${m.ledtrad}` : "Lyssna, gissa och satsa publik på mobilen";
  } else if (m.fas === "facit") {
    rubrik = `${m.facit.ar}`;
    under = `${m.facit.artist} – ${m.facit.titel}`;
  } else {
    const flest = Math.max(...m.spelare.map((s) => s.publik));
    const vinnare = m.spelare.filter((s) => s.publik === flest);
    const namn = vinnare.map((s) => s.namn).join(" & ");
    rubrik = `${namn} ${m.scener[vinnare[0].scen].slut}!`;
    under = `${tal(flest)} i publiken`;
    // Ensam på turné finns ingen att vinna över.
    if (m.spelare.length > 1) under += vinnare.length > 1 ? ". Delad seger!" : ". Det räckte till seger!";
  }
  $("rubrik").textContent = rubrik;
  $("under").textContent = under;
}

function spelaLjud(m) {
  if (m.ljud !== spelas) {
    spelas = m.ljud;
    if (spelas) {
      // #t= startar vid introt.
      ljud.src = `/ljud/${spelas}${m.start ? `#t=${m.start}` : ""}`;
    } else {
      ljud.pause();
      ljud.removeAttribute("src");
      ljud.load();
    }
  }
  ljud.volume = m.fas === "facit" ? 0.6 : 1;
  if (spelas && ljudPa && ljud.paused) {
    ljud.play().catch((e) => {
      if (e.name === "NotAllowedError") {
        ljudPa = false;
        $("ljudknapp").hidden = false;
      }
    });
  }
}

let senaste = null;

function visaLage(m) {
  senaste = m;
  document.body.dataset.fas = m.fas;
  slutar = performance.now() + m.kvarMs;
  $("adress").textContent = m.url.replace(/^http:\/\/|\/$/g, "");
  $("runda").textContent = m.fas === "fraga" || m.fas === "facit" ? `Spelning ${m.runda} av ${m.rundor}` : "";
  $("ljudknapp").hidden = ljudPa;
  visaAffisch(m);
  visaSpelare(m);
  spelaLjud(m);
  tick();
}

function tick() {
  const sek = Math.max(0, Math.ceil((slutar - performance.now()) / 1000));
  $("klocka").textContent = senaste?.fas === "fraga" ? sek : "";
  $("klocka").classList.toggle("brattom", sek <= 10);
}
setInterval(tick, 250);

const anslutning = skapaAnslutning({
  hej: () => ({ typ: "hej", roll: "tv" }),
  vidMeddelande(m) {
    if (m.typ !== "lage") return;
    // Efter en omstart av servern måste den få veta igen att ljudet är på.
    if (ljudPa && !m.ljudPa) anslutning.skicka({ typ: "ljudpa" });
    visaLage(m);
  },
  vidStatus(status) {
    $("status").hidden = status === "ansluten";
  },
});

$("ljudknapp").addEventListener("click", () => {
  ljudPa = true;
  $("ljudknapp").hidden = true;
  anslutning.skicka({ typ: "ljudpa" });
  if (senaste) spelaLjud(senaste);
});

ljud.addEventListener("error", () => {
  if (spelas) anslutning.skicka({ typ: "ljudfel", ljud: spelas });
});
