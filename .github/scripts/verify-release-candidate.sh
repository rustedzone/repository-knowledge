#!/bin/sh

set -eu

repository=rustedzone/repository-knowledge

fail() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

[ "$#" -eq 3 ] || fail "usage: $0 RELEASE_TAG REVIEWED_COMMIT ASSET_DIRECTORY"
tag=$1
commit=$2
asset_directory=$3

case "$tag" in
  *[!v0-9.]*) fail "candidate must use a stable semantic tag" ;;
esac
printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' ||
  fail "candidate must use a stable semantic tag"
[ "${#commit}" -eq 40 ] || fail "provide the full reviewed commit SHA"
case "$commit" in
  *[!0-9a-f]*) fail "provide the full reviewed commit SHA in lowercase" ;;
esac

command -v gh >/dev/null 2>&1 || fail "an authenticated GitHub CLI is required"
if command -v sha256sum >/dev/null 2>&1; then
  hash_command=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  hash_command=shasum
else
  fail "sha256sum or shasum is required"
fi

candidate=$(gh release view "$tag" --repo "$repository" \
  --json isDraft,isPrerelease,isImmutable --jq '(.isDraft | not) and .isPrerelease and .isImmutable')
[ "$candidate" = true ] || fail "the candidate must be a published immutable prerelease"
latest=$(gh api "repos/$repository/releases/latest" --jq '.tag_name')
[ -n "$latest" ] && [ "$latest" != "$tag" ] || fail "the candidate must be excluded from the stable latest endpoint"

# Keep all reads in the local download directory. The verifier never executes an asset.
cd -- "$asset_directory"
verify_provenance() {
  [ -f "$1" ] && [ ! -L "$1" ] || fail "missing regular release asset: $1"
  gh attestation verify "./$1" --repo "$repository" \
    --source-ref "refs/tags/$tag" \
    --source-digest "$commit" \
    --signer-workflow "$repository/.github/workflows/release.yml" >/dev/null ||
    fail "could not verify candidate provenance for $1"
}

verify_provenance SHA256SUMS
gh release verify-asset "$tag" ./SHA256SUMS --repo "$repository"

for asset in \
  repo-knowledge-linux-amd64 repo-knowledge-linux-arm64 \
  repo-knowledge-darwin-amd64 repo-knowledge-darwin-arm64 \
  repo-knowledge-windows-amd64.exe repo-knowledge-github-adapter.sh LICENSE
do
  [ -f "$asset" ] && [ ! -L "$asset" ] || fail "missing regular release asset: $asset"
  expected=$(awk -v name="$asset" '$2 == name || $2 == "*" name { print tolower($1) }' SHA256SUMS)
  [ "${#expected}" -eq 64 ] || fail "SHA256SUMS must have one valid digest for $asset"
  case "$expected" in
    *[!0-9a-f]*) fail "invalid SHA-256 digest for $asset" ;;
  esac
  if [ "$hash_command" = sha256sum ]; then
    actual=$(sha256sum "./$asset")
  else
    actual=$(shasum -a 256 "./$asset")
  fi
  [ "${actual%% *}" = "$expected" ] || fail "checksum mismatch for $asset"
  verify_provenance "$asset"
done

printf 'Verified %s at %s. Stable latest is %s. The verified assets are ready for smoke testing.\n' \
  "$tag" "$commit" "$latest"
