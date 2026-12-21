$identity = Join-Path $PSScriptRoot '..\internal\brand\identity.go'
if ((Get-Content -LiteralPath $identity -Raw) -notmatch '(?m)^\s*AgentVersion\s*=\s*"(\d+\.\d+\.\d+)"') {
    throw "Expected AgentVersion in major.minor.build format in $identity"
}
return $Matches[1]
