package main

import (
	"net"
	"strings"
)

type adress struct {
	kort string // nätverkskortets namn, t.ex. "Wi-Fi"
	ip   net.IP
}

func hittaAdresser() []adress {
	var ut []adress
	korten, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, k := range korten {
		if k.Flags&net.FlagUp == 0 || k.Flags&net.FlagLoopback != 0 {
			continue
		}
		adresser, err := k.Addrs()
		if err != nil {
			continue
		}
		for _, a := range adresser {
			if n, ok := a.(*net.IPNet); ok {
				ut = append(ut, adress{k.Name, n.IP})
			}
		}
	}
	return ut
}

// valjIP väljer den adress som mobilerna på hemmanätet troligast når.
// Vpn-kort (NordVPN m.fl.) och virtuella kort väljs bara i nödfall.
func valjIP(adresser []adress) string {
	basta, bastaPoang := "", 0
	for _, a := range adresser {
		ip := a.ip.To4()
		if ip == nil || !ip.IsPrivate() {
			continue
		}
		poang := 1000
		if ip[0] == 192 {
			poang += 20
		}
		namn := strings.ToLower(a.kort)
		for _, ord := range []string{"wi-fi", "wifi", "wlan", "ethernet"} {
			if strings.Contains(namn, ord) {
				poang += 50
				break
			}
		}
		for _, ord := range []string{"nord", "vpn", "tun", "tap", "wireguard", "tailscale", "vethernet", "wsl", "virtual", "vmware", "docker"} {
			if strings.Contains(namn, ord) {
				poang -= 500
				break
			}
		}
		if poang > bastaPoang {
			basta, bastaPoang = ip.String(), poang
		}
	}
	return basta
}
