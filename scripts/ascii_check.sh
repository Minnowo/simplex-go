#!/bin/sh
# Prints every line with a non-ASCII character in the repo's own files as
# path:line:text. Exits 0 if there is none, 1 if there is any, and 2 if
# grep fails on a file (for example a grep without -P support).
# .git, third_party/, libs/, .docker-home (build caches) and out/ are
# skipped, and so are the generated api/*_gen.go and api/schema_gen.json:
# they carry upstream's descriptions as they are.
set -eu

list=$(mktemp)
trap 'rm -f "$list"' EXIT
find . \( -path ./.git -o -path ./third_party -o -path ./libs -o -path ./.docker-home -o -path ./out \) -prune \
    -o -type f ! -name '*_gen.go' ! -name '*_gen.json' -print > "$list"

found=0
while IFS= read -r f; do
    rc=0
    grep -HnP '[^\x00-\x7F]' "$f" || rc=$?
    case "$rc" in
        0) found=1 ;;
        1) ;;
        *)
            echo "ascii: grep failed on $f" >&2
            exit 2
            ;;
    esac
done < "$list"

if [ "$found" -eq 1 ]; then
    echo "ascii: non-ASCII characters found" >&2
    exit 1
fi
echo "ascii: ok"
