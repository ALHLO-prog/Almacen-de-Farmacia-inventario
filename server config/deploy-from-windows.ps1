param(
    [Parameter(Mandatory = $true)]
    [string]$ServerHost,

    [Parameter(Mandatory = $true)]
    [string]$User,

    [int]$SshPort = 22
)

$ErrorActionPreference = "Stop"

$KitDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$EnvFile = Join-Path $KitDir "server.env"
if (-not (Test-Path $EnvFile)) {
    throw "No existe '$EnvFile'. Copia server.env.example a server.env y editalo antes de continuar."
}

$RemoteDir = "~/farmacia-setup"
$Target = "$User@$ServerHost"

Write-Host "==> [1/2] Subiendo archivos de configuracion a $Target`:$RemoteDir ..." -ForegroundColor Cyan
ssh -p $SshPort $Target "mkdir -p $RemoteDir"
if ($LASTEXITCODE -ne 0) { throw "No se pudo conectar por SSH a $Target." }

scp -P $SshPort `
    (Join-Path $KitDir "server.env") `
    (Join-Path $KitDir "01-bootstrap-ubuntu.sh") `
    (Join-Path $KitDir "02-deploy-app.sh") `
    (Join-Path $KitDir "03-setup-backups.sh") `
    (Join-Path $KitDir "04-update-app.sh") `
    "$Target`:$RemoteDir/"
if ($LASTEXITCODE -ne 0) { throw "Fallo la transferencia SCP." }

Write-Host "==> [2/2] Ejecutando instalacion completa en el servidor remoto..." -ForegroundColor Cyan
$RemoteCmd = "chmod +x $RemoteDir/*.sh && sed -i 's/\r$//' $RemoteDir/*.sh $RemoteDir/server.env && sudo bash $RemoteDir/01-bootstrap-ubuntu.sh && bash $RemoteDir/02-deploy-app.sh && sudo bash $RemoteDir/03-setup-backups.sh"
ssh -t -p $SshPort $Target $RemoteCmd
if ($LASTEXITCODE -ne 0) { throw "Fallo la configuracion remota en $Target." }

Write-Host ""
Write-Host "Instalacion completada. Revisa los mensajes de arriba para la IP y el dominio." -ForegroundColor Green
