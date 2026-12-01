#!/usr/bin/env bash
set -euo pipefail

repo_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
version=${1:-0.1.1}
output_dir=${2:-"$repo_dir/dist"}
dpkg --validate-version "$version"
mkdir -p "$output_dir"
stage=$(mktemp -d)
trap 'rm -r -- "$stage"' EXIT
arch=${AIQUOTA_DEB_ARCH:-$(dpkg --print-architecture)}
case "$arch" in
    amd64|arm64) ;;
    *) echo "Unsupported architecture: $arch" >&2; exit 1 ;;
esac

cd "$repo_dir"
install -d "$stage/DEBIAN" "$stage/usr/libexec/ai-quota"
install -m755 packaging/prerm packaging/postrm "$stage/DEBIAN/"
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath \
    -o "$stage/usr/libexec/ai-quota/ai-quota-core" ./cmd/ai-quota
chmod 755 "$stage/usr/libexec/ai-quota/ai-quota-core"
install -Dm755 packaging/ai-quota-launch "$stage/usr/bin/ai-quota"
install -Dm755 scripts/antigravity-statusline.sh "$stage/usr/libexec/ai-quota/antigravity-statusline"
install -Dm644 packaging/ai-quota.service "$stage/usr/lib/systemd/user/ai-quota.service"
install -Dm644 packaging/ai-quota.desktop "$stage/usr/share/applications/ai-quota.desktop"
install -Dm644 packaging/io.github.nyakooo.AIQuota.svg \
    "$stage/usr/share/icons/hicolor/scalable/apps/io.github.nyakooo.AIQuota.svg"
install -Dm644 LICENSE "$stage/usr/share/doc/ai-quota/copyright"
for file in gnome/ai-quota@aiquota/*; do
    install -Dm644 "$file" "$stage/usr/share/gnome-shell/extensions/ai-quota@aiquota/${file##*/}"
done

cat >"$stage/DEBIAN/control" <<CONTROL
Package: ai-quota
Version: $version
Architecture: $arch
Maintainer: Nyakooo <gongjie0422@163.com>
Section: utils
Priority: optional
Depends: gnome-shell (>= 50~), gnome-shell (<< 51~), systemd, init-system-helpers, jq, libnotify-bin
Description: GNOME top-bar monitor for Codex/GPT and Antigravity quota
 AIQuota displays the remaining usage and reset times for both providers.
CONTROL
dpkg-deb --root-owner-group --build "$stage" "$output_dir/ai-quota_${version}_${arch}.deb"
