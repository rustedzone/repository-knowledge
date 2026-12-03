#!/bin/sh

# Hash only files the agent has reviewed. This helper never edits coverage data.
set -eu

if [ "$#" -eq 0 ]; then
  printf 'usage: sh coverage-hashes.sh REPOSITORY_RELATIVE_FILE...\n' >&2
  exit 2
fi

root=$(git rev-parse --show-toplevel) || exit 2
root=$(cd "$root" && pwd -P)
cd "$root"

if command -v sha256sum >/dev/null 2>&1; then
  hash_command=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  hash_command=shasum
else
  printf 'error: sha256sum or shasum is required\n' >&2
  exit 2
fi

tab=$(printf '\t')
newline='
'
result=''
for path do
  case "$path" in
    ''|/*|..|../*|*/../*|*/..|*"$tab"*|*"$newline"*)
      printf 'error: unsafe repository-relative path: %s\n' "$path" >&2
      exit 2
      ;;
  esac
  if [ ! -f "$path" ] || [ -L "$path" ]; then
    printf 'error: expected a regular file: %s\n' "$path" >&2
    exit 2
  fi
  directory=$(cd -P "$(dirname "$path")" && pwd -P) || exit 2
  case "$directory" in
    "$root"|"$root"/*) ;;
    *) printf 'error: path escapes repository: %s\n' "$path" >&2; exit 2 ;;
  esac
  if [ "$hash_command" = shasum ]; then
    digest=$(shasum -a 256 < "$path")
  else
    digest=$(sha256sum < "$path")
  fi
  digest=${digest%% *}
  case "$digest" in
    *[!0-9a-fA-F]*|'') printf 'error: invalid SHA-256 for %s\n' "$path" >&2; exit 2 ;;
  esac
  if [ "${#digest}" -ne 64 ]; then
    printf 'error: invalid SHA-256 length for %s\n' "$path" >&2
    exit 2
  fi
  result="${result}${path}${tab}${digest}${newline}"
done
printf '%s' "$result"
