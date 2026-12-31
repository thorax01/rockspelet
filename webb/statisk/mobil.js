const $ = (id) => document.getElementById(id);

// Privat läge kan neka lagring. Då fungerar spelet ändå, men en omladdning
// kräver att man skriver sitt namn igen.
const minne = {
  las(n) { try { return localStorage.getItem(n) || ""; } catch { return ""; } },
  spara(n, v) { try { localStorage.setItem(n, v); } catch {} },
};

let token = minne.las("token");
let namn = minne.las("namn");
let anslutning = null;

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
        return;
      }
      if (m.typ !== "lage") return;
      token = m.token;
      namn = m.namn;
      minne.spara("token", token);
      minne.spara("namn", namn);
      $("fel").textContent = "";
      $("mitt-namn").textContent = m.namn;
      $("poang").textContent = m.poang;
      visa("spela");
    },
    vidStatus(status) {
      $("status").hidden = status === "ansluten";
      $("status").textContent =
        status === "ersatt" ? "Du spelar i en annan flik eller mobil." : "Ansluter igen…";
      $("knapp").disabled = status !== "ansluten";
    },
  });
}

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

$("knapp").addEventListener("click", () => {
  if (anslutning.skicka({ typ: "tryck" }) && navigator.vibrate) navigator.vibrate(20);
});

$("namn").value = namn;
if (token) starta();
else visa("logga-in");
