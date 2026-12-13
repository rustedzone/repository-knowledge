set -euo pipefail
repo=rustedzone/repository-knowledge
tag=v0.15.1
commit=613f1793ee77bd2ed28cf49216c02bbc15c8ad3e
mkdir published-assets
gh release view "$tag" --repo "$repo" --json tagName,isDraft,isImmutable \
  --jq '.tagName == "v0.15.1" and (.isDraft | not) and .isImmutable' | grep -x true
test "$(gh api "repos/$repo/git/ref/tags/$tag" --jq '.object.type')" = tag
tag_object=$(gh api "repos/$repo/git/ref/tags/$tag" --jq '.object.sha')
test "$(gh api "repos/$repo/git/tags/$tag_object" --jq '.object.sha')" = "$commit"
gh release download "$tag" --repo "$repo" --dir published-assets \
  --pattern 'repo-knowledge-*' --pattern LICENSE --pattern SHA256SUMS
cd published-assets
gh release verify-asset "$tag" SHA256SUMS --repo "$repo"
sha256sum --check --strict SHA256SUMS
for asset in SHA256SUMS LICENSE repo-knowledge-darwin-amd64 repo-knowledge-darwin-arm64 \
  repo-knowledge-linux-amd64 repo-knowledge-linux-arm64 repo-knowledge-windows-amd64.exe \
  repo-knowledge-github-adapter.sh
do
  gh attestation verify "$asset" --repo "$repo" --source-ref "refs/tags/$tag" \
    --source-digest "$commit" --signer-workflow "$repo/.github/workflows/release.yml"
done
