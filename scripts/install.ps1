$ErrorActionPreference = 'Stop'
if ($args.Count -gt 1 -or ($args.Count -eq 1 -and $args[0] -ne '--no-skills')) {
    throw 'Usage: .\install.ps1 [--no-skills]'
}
$bin = Join-Path $env:USERPROFILE '.local\bin'
$target = Join-Path $bin 'sa2.exe'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
if (Test-Path -LiteralPath $target -PathType Container) { throw "$target is a directory" }
$source = Join-Path $PSScriptRoot 'sa2.exe'
& $source --version
if ($LASTEXITCODE -ne 0) { throw 'Invalid sa2 executable' }
if ($source -ne $target) {
    $temp = Join-Path $bin ([IO.Path]::GetRandomFileName())
    try {
        Copy-Item -LiteralPath $source -Destination $temp
        Move-Item -LiteralPath $temp -Destination $target -Force
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
    }
}
if ($args.Count -eq 0) {
    & $target skills install
    if ($LASTEXITCODE -ne 0) { throw 'Skill installation failed' }
}
Write-Output "Installed $target"
if ($bin -notin ($env:Path -split ';')) { Write-Output "Add $bin to PATH to run sa2 by name." }
