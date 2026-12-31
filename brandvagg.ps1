# Släpper in mobilerna till spelet genom Windows-brandväggen.
# Öppnar bara TCP-port 8080, bara på privata nätverk och bara för det egna nätet.
#
#   Lägg till regeln:   dubbelklicka på brandvagg.cmd
#   Ta bort regeln:     brandvagg.cmd -TaBort
param([switch]$TaBort, [int]$Port = 8080)

$ErrorActionPreference = 'Stop'
$regel = 'Rockspelet'
$exe = Join-Path $PSScriptRoot 'rockspelet.exe'

$jag = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $jag.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Brandväggen kräver administratör. Windows frågar dig i en egen ruta.
    $argument = "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`" -Port $Port"
    if ($TaBort) { $argument += ' -TaBort' }
    Start-Process powershell.exe -Verb RunAs -ArgumentList $argument
    return
}

try {
    Get-NetFirewallRule -DisplayName $regel -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    if ($TaBort) {
        Write-Host 'Regeln är borttagen.' -ForegroundColor Green
    } else {
        New-NetFirewallRule -DisplayName $regel -Direction Inbound -Action Allow -Protocol TCP `
            -LocalPort $Port -Profile Private -RemoteAddress LocalSubnet | Out-Null
        Write-Host "Klart! Mobiler på samma wifi når nu port $Port." -ForegroundColor Green

        # Har man svarat Avbryt i Windows egen fråga finns en blockering för
        # programmet, och en blockering vinner alltid över en tillåtelse.
        $block = Get-NetFirewallApplicationFilter -Program $exe -ErrorAction SilentlyContinue |
            Get-NetFirewallRule | Where-Object { $_.Action -eq 'Block' -and $_.Direction -eq 'Inbound' }
        if ($block) {
            $block | Remove-NetFirewallRule
            Write-Host 'Tog också bort en gammal blockering av rockspelet.exe.' -ForegroundColor Green
        }

        $publika = Get-NetConnectionProfile | Where-Object NetworkCategory -eq 'Public'
        foreach ($n in $publika) {
            Write-Host "OBS: nätverket '$($n.Name)' är inställt som offentligt, så regeln gäller inte där." -ForegroundColor Yellow
            Write-Host '     Är det ditt hemmanät? Ändra till Privat i Inställningar > Nätverk och internet.'
        }
    }
} catch {
    Write-Host "Något gick fel: $_" -ForegroundColor Red
}
Read-Host 'Tryck Enter för att stänga'
