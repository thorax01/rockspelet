const lista = document.getElementById("spelare");
const rader = new Map(); // spelar-id -> element

function nyRad(id) {
  const li = document.createElement("li");
  const namn = document.createElement("span");
  const poang = document.createElement("span");
  namn.className = "namn";
  poang.className = "siffra";
  li.append(namn, poang);
  lista.append(li);
  const rad = { li, namn, poang, senast: null };
  rader.set(id, rad);
  return rad;
}

function visaLage(m) {
  document.getElementById("adress").textContent = m.url.replace(/^http:\/\/|\/$/g, "");
  document.getElementById("tomt").hidden = m.spelare.length > 0;

  // Har servern startats om finns gamla rader som ska bort.
  const kvar = new Set(m.spelare.map((s) => s.id));
  for (const [id, rad] of rader) {
    if (!kvar.has(id)) {
      rad.li.remove();
      rader.delete(id);
    }
  }

  for (const s of m.spelare) {
    const rad = rader.get(s.id) || nyRad(s.id);
    rad.namn.textContent = s.namn;
    rad.poang.textContent = s.poang;
    rad.li.classList.toggle("borta", !s.ansluten);
    if (rad.senast !== null && s.poang > rad.senast) {
      rad.poang.getAnimations().forEach((a) => a.cancel());
      rad.poang.animate(
        [{ transform: "scale(1.6)" }, { transform: "scale(1)" }],
        { duration: 300, easing: "ease-out" }
      );
    }
    rad.senast = s.poang;
  }
}

skapaAnslutning({
  hej: () => ({ typ: "hej", roll: "tv" }),
  vidMeddelande: (m) => m.typ === "lage" && visaLage(m),
  vidStatus: (status) => {
    document.getElementById("status").hidden = status === "ansluten";
  },
});
