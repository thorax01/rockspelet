const $ = (id) => document.getElementById(id);
const tal = (n) => n.toLocaleString("sv-SE");

// Privat läge kan neka lagring. Då fungerar spelet ändå, men en omladdning
// kräver att man skriver sitt namn igen.
const minne = {
  las(n) { try { return localStorage.getItem(n) || ""; } catch { return ""; } },
  spara(n, v) { try { localStorage.setItem(n, v); } catch {} },
};

let token = minne.las("token");
let namn = minne.las("namn");
let anslutning = null;
let lage = null;
let slutar = 0;
let utkast = { runda: 0, ar: 1985, procent: 10 };
let skickaSnart = 0;

const hej = () => ({ typ: "hej", roll: "spelare", token, namn });

function visa(sida) {
  $("logga-in").hidden = sida !== "logga-in";
  $("spela").hidden = sida !== "spela";
}

function starta() {
  anslutning = skapaAnslutning({
    hej,
    vidMeddelande(m) {
      if (m.typ === "fel") {
        token = "";
        $("fel").textContent = m.text;
        visa("logga-in");
      } else if (m.typ === "lage") {
        token = m.token;
        namn = m.namn;
        minne.spara("token", token);
        minne.spara("namn", namn);
        $("fel").textContent = "";
        visa("spela");
        visaLage(m);
      }
    },
    vidStatus(status) {
      $("status").hidden = status === "ansluten";
      $("status").textContent =
        status === "ersatt" ? "Du spelar i en annan flik eller mobil." : "Ansluter igen…";
      $("spela").inert = status !== "ansluten";
    },
  });
}

function visaLage(m) {
  lage = m;
  slutar = performance.now() + m.kvarMs;
  $("mitt-namn").textContent = m.namn;
  $("scen").textContent = m.scen;
  $("publik").textContent = tal(m.publik);

  const svarar = m.fas === "fraga" && !(m.svar && m.svar.klar);
  $("fraga").hidden = !svarar;
  $("besked").hidden = svarar;
  if (svarar) visaFraga(m);
  else visaBesked(m);
  tick();
}

function visaFraga(m) {
  // Bara en ny runda får ändra det man håller på att ställa in.
  if (utkast.runda !== m.runda) {
    utkast = { runda: m.runda, ar: m.svar?.ar ?? 1985, procent: m.svar?.procent ?? 10 };
  }
  $("runda").textContent = `Spelning ${m.runda} av ${m.rundor}`;
  $("reglage").min = 1950;
  $("reglage").max = m.maxAr;
  $("satsningar").replaceChildren(...m.satsningar.map((s) => {
    const b = document.createElement("button");
    const antal = document.createElement("b");
    b.type = "button";
    b.dataset.procent = s.procent;
    antal.textContent = tal(s.antal);
    b.append(s.namn, antal);
    b.onclick = () => andra({ procent: s.procent });
    return b;
  }));
  ritaUtkast();
}

function ritaUtkast() {
  $("ar").textContent = utkast.ar;
  $("reglage").value = utkast.ar;
  for (const b of $("satsningar").children) {
    b.setAttribute("aria-pressed", String(Number(b.dataset.procent) === utkast.procent));
  }
}

function andra(nytt) {
  Object.assign(utkast, nytt);
  utkast.ar = Math.min(lage.maxAr, Math.max(1950, utkast.ar));
  ritaUtkast();
  // Servern får utkastet löpande, så att det räknas om tiden tar slut.
  clearTimeout(skickaSnart);
  skickaSnart = setTimeout(() => skickaSvar(false), 150);
}

function skickaSvar(klar) {
  clearTimeout(skickaSnart);
  anslutning.skicka({ typ: "svar", ...utkast, klar });
}

function visaBesked(m) {
  let stort = "";
  let smatt = "";
  let knapp = "";
  let klass = "";
  if (m.fas === "lobby") {
    stort = "Du är med!";
    smatt = m.ljudPa ? "Starta när alla har gått med." : "Klicka först på tv-sidan på datorn för att slå på ljudet.";
    knapp = m.ljudPa ? "Starta turnén" : "";
  } else if (m.fas === "fraga") {
    const s = m.satsningar.find((x) => x.procent === m.svar.procent);
    stort = `${m.svar.ar}`;
    smatt = `Låst. Du satsar ${tal(s.antal)} i publiken.`;
  } else if (m.fas === "facit") {
    const r = m.resultat;
    klass = r ? r.utfall : "";
    [stort, smatt] = resultatText(m, r);
    knapp = m.runda < m.rundor ? "Nästa låt" : "Visa slutresultatet";
  } else {
    if (m.antal === 1) stort = "Turnén är slut";
    else stort = m.plats === 1 ? "Du vann turnén!" : `Plats ${m.plats}`;
    smatt = `Du ${m.slut}, med ${tal(m.publik)} i publiken.`;
    knapp = "Ny turné";
  }
  $("stort").textContent = stort;
  $("smatt").textContent = smatt;
  $("besked").className = klass;
  $("vidare").textContent = knapp;
  $("vidare").hidden = !knapp;
}

function resultatText(m, r) {
  const f = m.facit;
  if (!r) return [`${f.ar}`, "Du är med från nästa låt."];
  const fel = Math.abs(r.ar - f.ar);
  const gissning = `Du gissade ${r.ar}, rätt var ${f.ar}.`;
  switch (r.utfall) {
    case "fulltraff": return [`+${tal(r.andring)}`, `Fullträff! ${f.ar} på pricken ger dubbel publik.`];
    case "fullsatt": return [`+${tal(r.andring)}`, `Fullsatt! Bara ${fel} år fel. ${gissning}`];
    case "halvfullt": return ["±0", `Halvfullt hus. ${gissning}`];
    case "utbuad": return [r.andring ? `−${tal(-r.andring)}` : "±0", `Utbuad! ${gissning}`];
    default: return ["±0", `Inställd spelning, du svarade inte. Rätt var ${f.ar}.`];
  }
}

function tick() {
  $("klocka").textContent = `${Math.max(0, Math.ceil((slutar - performance.now()) / 1000))} s`;
}
setInterval(tick, 250);

$("logga-in").addEventListener("submit", (e) => {
  e.preventDefault();
  namn = $("namn").value.trim();
  if (!namn) {
    $("fel").textContent = "Skriv ett namn först.";
    return;
  }
  $("fel").textContent = "";
  $("namn").blur();
  if (!anslutning) starta();
  else if (!anslutning.skicka(hej())) $("fel").textContent = "Ingen kontakt med spelet ännu. Försök igen strax.";
});

$("reglage").addEventListener("input", (e) => andra({ ar: Number(e.target.value) }));
for (const b of document.querySelectorAll("[data-steg]")) {
  b.addEventListener("click", () => andra({ ar: utkast.ar + Number(b.dataset.steg) }));
}
$("las").addEventListener("click", () => {
  skickaSvar(true);
  if (navigator.vibrate) navigator.vibrate(20);
});
$("vidare").addEventListener("click", () => {
  anslutning.skicka({ typ: "vidare", fas: lage.fas, runda: lage.runda });
});

$("namn").value = namn;
if (token) starta();
else visa("logga-in");
