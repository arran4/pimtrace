#!/usr/bin/env bash
# Verify the proposed package identity, exact selected release assets and index.
set -euo pipefail
candidate=$(realpath "${1:?candidate directory}")
tag=${2:?release tag}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
cd "$candidate"
index=pull-packager-index.json
version=${tag#v}
pkg=pimtrace-bin
category=net-misc
ebuild="$pkg-$version.ebuild"
metadata="$ebuild.metadata.xml"
jq -e --arg tag "$tag" --arg repo "arran4/pimtrace" --arg atom "$category/$pkg" --arg ebuild "$ebuild" --arg metadata "$metadata" '
  .version == 1 and .repository == $repo and .tag == $tag and
  (.files | length == 2) and
  any(.files[]; .target == "ebuild" and .asset == $ebuild and .path == ($atom + "/" + $ebuild)) and
  any(.files[]; .target == "gentoo-metadata" and .asset == $metadata and .path == ($atom + "/metadata.xml")) and
  all(.files[]; (.sha256 | test("^[a-f0-9]{64}$")))
' "$index" >/dev/null
while IFS=$'\t' read -r hash asset; do
  printf '%s  %s\n' "$hash" "$asset" | sha256sum --check --strict
done < <(jq -r '.files[] | [.sha256,.asset] | @tsv' "$index")
bash -n "$ebuild"
grep -Eq "^LICENSE=['\"]?AGPL-3['\"]?$" "$ebuild"
grep -Fq 'amd64? ( >=sys-libs/glibc-2.34 )' "$ebuild"
grep -Fq 'KEYWORDS="~amd64 ~arm64 ~x86"' "$ebuild"
grep -Eq "^[[:space:]]+exeinto ['\"]?/opt/bin['\"]?$" "$ebuild"
for arch in amd64 arm64 386; do
  grep -Fq "https://github.com/arran4/pimtrace/releases/download/$tag/pimtrace_${version}_linux_${arch}.tar.gz" "$ebuild"
done
[[ $(grep -c 'https://github.com/arran4/pimtrace/releases/download/' "$ebuild") == 3 ]]
for exe in csvtrace icaltrace mailtrace; do
  grep -Eq "^[[:space:]]+doexe ['\"]?$exe['\"]?([[:space:]]|$)" "$ebuild"
done
for doc in LICENSE readme.MD; do
  grep -F "dodoc" "$ebuild" | grep -Fq "$doc"
done
grep -Fq 'gentoo@arran4.com' "$metadata"
