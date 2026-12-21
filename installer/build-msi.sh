#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "Usage: $0 <server-url> <enrollment-token> [out-dir]"
  exit 1
fi

SERVER_URL="$1"
[[ -n "$2" ]] || { echo "Missing enrollment token" >&2; exit 1; }
OUT_DIR="${3:-dist}"
WIX_IMAGE="${WIX_IMAGE:-singularity-mdm-wix-builder:local}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(sed -nE 's/^[[:space:]]*AgentVersion[[:space:]]*=[[:space:]]*"([0-9]+\.[0-9]+\.[0-9]+)".*/\1/p' "$ROOT/internal/brand/identity.go")"
[[ -n "$VERSION" ]] || { echo "Missing AgentVersion" >&2; exit 1; }
INSTALLER_DIR="$ROOT/installer"
STAGING_DIR="$INSTALLER_DIR/staging"
OUTPUT_DIR="$INSTALLER_DIR/$OUT_DIR"
OUTPUT_MSI="$OUTPUT_DIR/singularity-agent.msi"

mkdir -p "$STAGING_DIR" "$OUTPUT_DIR"

echo "Building singularity-agent.exe ..."
cd "$ROOT"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o "$STAGING_DIR/singularity-agent.exe" .

cd "$INSTALLER_DIR"
export MDM_MSI_ENROLLMENT="$2"
wix_args=(
  build Package.wxs -arch x64 -pdbtype none
  -d "ServerUrl=$SERVER_URL"
  -d "AgentVersion=$VERSION"
  -d "PackageType=enrollment"
  -d "AgentBinary=staging/singularity-agent.exe"
  -o "$OUT_DIR/singularity-agent.msi"
)

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
  echo "Building singularity-agent.msi with WiX in Docker ..."
  docker build -f Dockerfile.wix -t "$WIX_IMAGE" "$INSTALLER_DIR"
  docker run --rm \
    -e MDM_MSI_ENROLLMENT \
    -v "$ROOT:/src" \
    -w /src/installer \
    "$WIX_IMAGE" "${wix_args[@]}"
elif command -v wix >/dev/null 2>&1; then
  echo "Building singularity-agent.msi with local WiX ..."
  wix "${wix_args[@]}"
else
  echo "Start Docker Desktop or install WiX (dotnet tool install --global wix)." >&2
  exit 1
fi

if [[ ! -f "$OUTPUT_MSI" ]]; then
  echo "MSI was not created: $OUTPUT_MSI" >&2
  exit 1
fi

echo "Done: $OUTPUT_MSI"
