package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
)

// Provläget används när musik/ är tom. Banden är påhittade och riffen räknas
// fram här, så årtalet får gissas med hjälp av en ledtråd.
func demolatar() []lat {
	latar := []lat{
		{Titel: "Grus i förgasaren", Artist: "Hjulspåren", Ar: 1957, ledtrad: "Brylkräm, jukebox och en raggarbil som just har blivit modern."},
		{Titel: "Paraplyer på Carnaby", Artist: "Fröken Fuzz", Ar: 1966, ledtrad: "Popbanden har likadana kostymer, och svensk tv är fortfarande svartvit."},
		{Titel: "Lera upp till knäna", Artist: "Kollektivet Månsken", Ar: 1969, ledtrad: "Samma sommar som människan landade på månen."},
		{Titel: "Platåskor i motvind", Artist: "Glitterkommandot", Ar: 1974, ledtrad: "Samma vår vann en svensk låt i Brighton."},
		{Titel: "Tre ackord räcker", Artist: "Säkerhetsnålarna", Ar: 1977, ledtrad: "Punken har nått Sverige, och Elvis dör i augusti."},
		{Titel: "Hårspray över Ådalen", Artist: "Spandexlejonen", Ar: 1986, ledtrad: "En svensk nedräkning ligger etta över hela Europa."},
		{Titel: "Flanell och regn", Artist: "Tvättstugan", Ar: 1991, ledtrad: "En baby simmar efter en sedel på ett skivomslag."},
		{Titel: "Modem i moll", Artist: "Uppringd", Ar: 1999, ledtrad: "Alla är oroliga för vad datorerna gör vid nyår."},
		{Titel: "Garaget är för litet", Artist: "The Randiga Tröjorna", Ar: 2001, ledtrad: "Den första iPoden kommer i butik."},
		{Titel: "Skärmtid", Artist: "Notisen", Ar: 2012, ledtrad: "En sydkoreansk hästdans når en miljard visningar."},
	}
	for i := range latar {
		latar[i].ljud = riff(uint64(i + 1))
	}
	return latar
}

// riff gör en liten loop med dist, bas och trummor som wav.
func riff(fro uint64) []byte {
	const hz = 22050
	r := rand.New(rand.NewPCG(fro, 1977))
	skala := []float64{0, 3, 5, 7, 10, 12}
	grund := 82.41 * math.Pow(2, float64(r.IntN(6))/12) // runt låga E
	takt := 60 / (100 + float64(r.IntN(70))) / 2        // en åttondel i sekunder

	var toner [16]float64 // 0 är paus
	for i := range toner {
		if i%4 == 0 || r.Float64() < 0.65 {
			toner[i] = grund * math.Pow(2, skala[r.IntN(len(skala))]/12)
		}
	}
	prov := make([]int16, int(takt*16*4*hz))
	for i := range prov {
		t := float64(i) / hz
		steg := int(t / takt)
		lokal := t - float64(steg)*takt
		ton := toner[steg%16]

		// Grundton och kvint genom tanh låter som en överstyrd förstärkare.
		gitarr := math.Sin(2*math.Pi*ton*t) + math.Sin(2*math.Pi*ton*1.5*t)
		v := 0.28 * math.Tanh(5*gitarr) * math.Exp(-2.5*lokal)
		v += 0.25 * math.Sin(math.Pi*ton*t)
		switch steg % 4 {
		case 0:
			v += 0.6 * math.Sin(2*math.Pi*55*lokal) * math.Exp(-12*lokal)
		case 2:
			v += 0.35 * (r.Float64()*2 - 1) * math.Exp(-18*lokal)
		}
		v += 0.08 * (r.Float64()*2 - 1) * math.Exp(-60*lokal)
		prov[i] = int16(math.Max(-1, math.Min(1, v)) * 30000)
	}

	var b bytes.Buffer
	langd := uint32(len(prov) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+langd)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Storlek         uint32
		Format, Kanaler uint16
		Hz, BytePerSek  uint32
		Block, Bitar    uint16
	}{16, 1, 1, hz, hz * 2, 2, 16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, langd)
	binary.Write(&b, binary.LittleEndian, prov)
	return b.Bytes()
}
