#!/usr/bin/env bash
# Build per-platform MCP Bundle (.mcpb) files for etims-mcp from the
# GoReleaser release archives, and (optionally) rewrite server.json so its
# packages[] point at the freshly built bundles with matching sha256s.
#
# Usage:
#   scripts/build-mcpb.sh <version> <archives_dir> <out_dir> [--write-server-json <path>]
#
# <version>      bare version, no leading "v" (e.g. 0.1.0)
# <archives_dir> directory holding the GoReleaser archives for that version
# <out_dir>      directory to write the .mcpb files into
set -euo pipefail

VERSION="${1:?usage: build-mcpb.sh <version> <archives_dir> <out_dir> [--write-server-json <path>]}"
ARCHIVES_DIR="${2:?missing archives_dir}"
OUT_DIR="${3:?missing out_dir}"
shift 3 || true

WRITE_SERVER_JSON=""
if [ "${1:-}" = "--write-server-json" ]; then
  WRITE_SERVER_JSON="${2:?missing server.json path}"
fi

NAME="io.github.bigwalkdoe/etims-mcp"
DESC="MCP server for safe Kenya eTIMS / GavaConnect invoicing for AI agents."
REPO="https://github.com/bigwalkdoe/etims-mcp"
BASE="${REPO}/releases/download/v${VERSION}"

mkdir -p "$OUT_DIR"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

build_one() {
  local os="$1" plat="$2" binname="$3" file="$4"
  local dir="$WORK/b_${os}"
  local xdir="$WORK/x_${os}"
  mkdir -p "$dir/server" "$xdir"
  case "$file" in
    *.zip) unzip -q "$ARCHIVES_DIR/$file" -d "$xdir" ;;
    *)     tar xzf "$ARCHIVES_DIR/$file" -C "$xdir" ;;
  esac
  local src
  src="$(find "$xdir" -maxdepth 2 -type f \( -name 'etims-mcp' -o -name 'etims-mcp.exe' \) | head -1)"
  if [ -z "$src" ]; then
    echo "no etims-mcp binary found in $file" >&2
    return 1
  fi
  cp "$src" "$dir/server/$binname"
  chmod +x "$dir/server/$binname"
  cat > "$dir/manifest.json" <<EOF
{
  "manifest_version": "0.3",
  "name": "$NAME",
  "display_name": "etims-mcp",
  "version": "$VERSION",
  "description": "$DESC",
  "author": { "name": "bigwalkdoe", "url": "https://github.com/bigwalkdoe" },
  "repository": { "type": "git", "url": "$REPO" },
  "license": "Apache-2.0",
  "server": {
    "type": "binary",
    "entry_point": "server/$binname",
    "mcp_config": { "command": "server/$binname", "args": [] }
  },
  "compatibility": { "platforms": ["$plat"] }
}
EOF
  npx -y @anthropic-ai/mcpb pack "$dir" "$OUT_DIR/etims-mcp_${VERSION}_${os}.mcpb" >/dev/null
  echo "packed etims-mcp_${VERSION}_${os}.mcpb"
}

build_one linux_amd64   linux  etims-mcp     "etims-mcp_${VERSION}_linux_amd64.tar.gz"
build_one linux_arm64   linux  etims-mcp     "etims-mcp_${VERSION}_linux_arm64.tar.gz"
build_one darwin_amd64  darwin etims-mcp     "etims-mcp_${VERSION}_darwin_amd64.tar.gz"
build_one darwin_arm64  darwin etims-mcp     "etims-mcp_${VERSION}_darwin_arm64.tar.gz"
build_one windows_amd64 win32  etims-mcp.exe "etims-mcp_${VERSION}_windows_amd64.zip"
build_one windows_arm64 win32  etims-mcp.exe "etims-mcp_${VERSION}_windows_arm64.zip"

if [ -n "$WRITE_SERVER_JSON" ]; then
  OUT_DIR="$OUT_DIR" BASE="$BASE" VERSION="$VERSION" WRITE_SERVER_JSON="$WRITE_SERVER_JSON" node - <<'NODE'
const fs = require("fs");
const path = require("path");
const crypto = require("crypto");
const { OUT_DIR, BASE, VERSION, WRITE_SERVER_JSON } = process.env;
const platforms = ["linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64", "windows_amd64", "windows_arm64"];
const packages = platforms.map((p) => {
  const file = `etims-mcp_${VERSION}_${p}.mcpb`;
  const buf = fs.readFileSync(path.join(OUT_DIR, file));
  const sha = crypto.createHash("sha256").update(buf).digest("hex");
  return {
    registryType: "mcpb",
    identifier: `${BASE}/${file}`,
    version: VERSION,
    fileSha256: sha,
    transport: { type: "stdio" },
  };
});
const j = JSON.parse(fs.readFileSync(WRITE_SERVER_JSON, "utf8"));
j.version = VERSION;
j.packages = packages;
fs.writeFileSync(WRITE_SERVER_JSON, JSON.stringify(j, null, 2) + "\n");
console.log("rewrote " + WRITE_SERVER_JSON + " with " + packages.length + " mcpb packages");
NODE
fi
