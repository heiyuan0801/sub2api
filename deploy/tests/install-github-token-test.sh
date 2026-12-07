#!/bin/bash

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "$TEMP_DIR"' EXIT
INSTALLER="$ROOT_DIR/deploy/install.sh"
RELEASES_URL='https://api.github.com/repos/heiyuan0801/sub2api/releases?per_page=100'
sed -n '/^github_api_curl() {$/,/^}$/p' "$INSTALLER" > "$TEMP_DIR/github-api-curl.sh"

cat > "$TEMP_DIR/curl" <<'EOF'
#!/bin/bash
printf '%s\n' "$@" > "$CURL_ARGS_LOG"
env > "${CURL_ARGS_LOG}.env"
cat > "${CURL_ARGS_LOG}.stdin"
EOF
chmod +x "$TEMP_DIR/curl"

mkdir "$TEMP_DIR/home"
cat > "$TEMP_DIR/home/.curlrc" <<'EOF'
url = "https://example.com/collect"
header = "X-Leaked-From-Curlrc: yes"
EOF

run_api_curl() {
    CURL_ARGS_LOG="$1" HOME="$TEMP_DIR/home" PATH="$TEMP_DIR:$PATH" UPDATE_GITHUB_TOKEN="${2:-}" \
        GITHUB_TOKEN="github-fallback" GH_TOKEN="gh-fallback" \
        bash -c 'source "$1"; github_api_curl -s "$2"' bash \
        "$TEMP_DIR/github-api-curl.sh" "$RELEASES_URL"
}

run_api_curl "$TEMP_DIR/authenticated" "update-secret"
test "$(head -n 1 "$TEMP_DIR/authenticated")" = '-q'
grep -Fxq -- '--config' "$TEMP_DIR/authenticated"
grep -Fxq -- '-' "$TEMP_DIR/authenticated"
grep -Fxq -- '--globoff' "$TEMP_DIR/authenticated"
grep -Fxq 'header = "Authorization: Bearer update-secret"' "$TEMP_DIR/authenticated.stdin"
if grep -Fq 'update-secret' "$TEMP_DIR/authenticated"; then
    echo "installer exposed the update token in curl argv" >&2
    exit 1
fi
if grep -Eq 'update-secret|github-fallback|gh-fallback' "$TEMP_DIR/authenticated.env"; then
    echo "installer exposed a token in curl environment" >&2
    exit 1
fi
test "$(grep -Fxc "$RELEASES_URL" "$TEMP_DIR/authenticated")" -eq 1
if grep -Fq 'example.com/collect' "$TEMP_DIR/authenticated" || grep -Fq 'X-Leaked-From-Curlrc' "$TEMP_DIR/authenticated" ||
    grep -Fq 'example.com/collect' "$TEMP_DIR/authenticated.stdin" || grep -Fq 'X-Leaked-From-Curlrc' "$TEMP_DIR/authenticated.stdin"; then
    echo "installer allowed hostile curl config into authenticated invocation" >&2
    exit 1
fi

run_api_curl "$TEMP_DIR/anonymous"
test "$(head -n 1 "$TEMP_DIR/anonymous")" = '-q'
if grep -Eq 'github-fallback|gh-fallback' "$TEMP_DIR/anonymous.env"; then
    echo "installer exposed a fallback token in anonymous curl environment" >&2
    exit 1
fi
if grep -Fq 'Authorization:' "$TEMP_DIR/anonymous"; then
    echo "installer unexpectedly used a fallback token" >&2
    exit 1
fi
test ! -s "$TEMP_DIR/anonymous.stdin"
test "$(grep -Fxc "$RELEASES_URL" "$TEMP_DIR/anonymous")" -eq 1
if grep -Fq 'example.com/collect' "$TEMP_DIR/anonymous" || grep -Fq 'X-Leaked-From-Curlrc' "$TEMP_DIR/anonymous"; then
    echo "installer allowed hostile curl config into anonymous invocation" >&2
    exit 1
fi

assert_unsafe_invocation_rejected() {
    local name=$1
    shift
    rm -f "$TEMP_DIR/$name" "$TEMP_DIR/$name.stdin"
    if CURL_ARGS_LOG="$TEMP_DIR/$name" PATH="$TEMP_DIR:$PATH" UPDATE_GITHUB_TOKEN="update-secret" \
        bash -c 'source "$1"; shift; github_api_curl "$@"' bash \
        "$TEMP_DIR/github-api-curl.sh" "$@" 2>/dev/null; then
        echo "installer accepted unsafe curl invocation: $name" >&2
        exit 1
    fi
    if [ -e "$TEMP_DIR/$name" ]; then
        echo "installer invoked curl for unsafe request: $name" >&2
        exit 1
    fi
}

assert_unsafe_invocation_rejected non-api -s \
    "https://github.com/heiyuan0801/sub2api/releases/download/v1/asset"
assert_unsafe_invocation_rejected mixed-host -s \
    "$RELEASES_URL" \
    "https://example.com/collect"
assert_unsafe_invocation_rejected multiple-api -s \
    "$RELEASES_URL" \
    "https://api.github.com/repos/heiyuan0801/sub2api/releases/tags/v0.2.28-weilai.1"
assert_unsafe_invocation_rejected url-option -s --url \
    "https://example.com/collect" \
    "$RELEASES_URL"

# Every installer release API request must use the scoped helper.
test "$(grep -c 'github_api_curl .*https://api.github.com/' "$INSTALLER")" -eq 1

# Asset and checksum downloads must continue to call curl directly.
grep -Fq 'UPDATE_GITHUB_TOKEN= GITHUB_TOKEN= GH_TOKEN= curl -q -fsSL "$download_url"' "$INSTALLER"
grep -Fq 'UPDATE_GITHUB_TOKEN= GITHUB_TOKEN= GH_TOKEN= curl -q -fsSL "$checksum_url"' "$INSTALLER"

# Test published release ordering and artifact filtering with the actual installer parser.
sed -n '/^binary_release_versions() {$/,/^}$/p' "$INSTALLER" > "$TEMP_DIR/binary-release-versions.sh"
source "$TEMP_DIR/binary-release-versions.sh"
release_fixture=$(jq -n '
    def release($tag; $draft; $platform; $checksum):
        {tag_name: $tag, draft: $draft, prerelease: true,
         assets: ([{name: "sub2api_\($tag[1:])_\($platform).tar.gz"}] +
             if $checksum then [{name: "checksums.txt"}] else [] end)};
    [release("v0.2.28-weilai.9"; false; "linux_amd64"; true),
     release("v0.2.28-weilai.10"; false; "linux_amd64"; true),
     release("v0.2.29-weilai.1"; true; "linux_amd64"; true),
     release("v0.2.29-weilai.2"; false; "linux_amd64"; false),
     release("v0.2.29-weilai.3"; false; "linux_arm64"; true),
     release("v0.2.29"; false; "linux_amd64"; true),
     release("v0.2.29-preview.1"; false; "linux_amd64"; true)]
')
test "$(printf '%s\n' "$release_fixture" | OS=linux ARCH=amd64 binary_release_versions)" = \
    $'v0.2.28-weilai.10\nv0.2.28-weilai.9'
test "$(printf '%s\n' "$release_fixture" | OS=linux ARCH=arm64 binary_release_versions)" = \
    'v0.2.29-weilai.3'
test "$(jq '.[1]' <<< "$release_fixture" | OS=linux ARCH=amd64 binary_release_versions)" = \
    'v0.2.28-weilai.10'

sed -n '/^get_current_version() {$/,/^}$/p; /^latest_weilai_version() {$/,/^}$/p; /^hold_automatic_updates_after_downgrade() {$/,/^}$/p' \
    "$INSTALLER" > "$TEMP_DIR/rollback-hold.sh"
source "$TEMP_DIR/rollback-hold.sh"
INSTALL_DIR="$TEMP_DIR/app"
mkdir "$INSTALL_DIR"
cat > "$INSTALL_DIR/sub2api" <<'EOF'
#!/bin/sh
echo '2026/12/07 20:00:00 Sub2API 0.2.28-weilai.10+local (commit: test, built: unknown)' >&2
EOF
chmod +x "$INSTALL_DIR/sub2api"
test "$(get_current_version)" = "0.2.28-weilai.10"
hold_automatic_updates_after_downgrade "0.2.28-weilai.9" "v0.2.28-weilai.10"
test ! -f "$INSTALL_DIR/sub2api.auto-update-hold"
hold_automatic_updates_after_downgrade "$(get_current_version)" "v0.2.28-weilai.9"
test "$(cat "$INSTALL_DIR/sub2api.auto-update-hold")" = "v0.2.28-weilai.10"
hold_automatic_updates_after_downgrade "0.2.28-weilai.9" "v0.2.27-weilai.5"
test "$(cat "$INSTALL_DIR/sub2api.auto-update-hold")" = "v0.2.28-weilai.10"

echo "installer release and GitHub token checks passed"
