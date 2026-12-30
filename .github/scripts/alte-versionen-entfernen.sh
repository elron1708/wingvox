#!/usr/bin/env bash
# Loescht nach einem Release alle aelteren Releases samt Dateien und Tags.
# Wunsch des Projektinhabers: Es soll immer nur die neueste Version geben.
# Aufruf: alte-versionen-entfernen.sh v1.5.8   (braucht gh, GH_TOKEN, GITHUB_REPOSITORY)
set -euo pipefail

neu="$1"
repo="repos/${GITHUB_REPOSITORY:?}"
muster='^v[0-9]+\.[0-9]+\.[0-9]+$'
[[ "$neu" =~ $muster ]] || { echo "Kein Versions-Tag: $neu"; exit 1; }

# Erst wenn die neue Version wirklich die aktuelle ist und alle Dateien hat.
stand="$(gh api "$repo/releases/latest" --jq '"\(.tag_name) \([.assets[] | select(.state == "uploaded")] | length)"')"
if [[ "$stand" != "$neu 5" ]]; then
  echo "Nichts geloescht: erwartet '$neu 5', gefunden '$stand'"
  exit 1
fi

aelter() { # wahr, wenn $1 eine kleinere Version als $neu ist
  [[ "$1" =~ $muster && "$1" != "$neu" && "$(printf '%s\n%s\n' "$1" "$neu" | sort -V | head -n 1)" == "$1" ]]
}

releases="$(gh api --paginate "$repo/releases?per_page=100" --jq '.[] | "\(.id) \(.tag_name)"')"
while read -r id tag; do
  if [[ -n "$id" ]] && aelter "$tag"; then
    echo "Loesche Release $tag"
    gh api -X DELETE "$repo/releases/$id"
  fi
done <<< "$releases"

tags="$(gh api --paginate "$repo/git/matching-refs/tags/v" --jq '.[].ref')"
while read -r ref; do
  tag="${ref#refs/tags/}"
  if [[ -n "$tag" ]] && aelter "$tag"; then
    echo "Loesche Tag $tag"
    gh api -X DELETE "$repo/git/refs/tags/$tag"
  fi
done <<< "$tags"
