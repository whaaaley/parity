#!/usr/bin/env bash
set -euo pipefail
code='*.go'; others='diffutils|*.c|https://git.savannah.gnu.org/git/diffutils.git|v3.10 copier|*.py|https://github.com/copier-org/copier|v9.19.1' # this project's files, then any projects to compare as name|files|repository|tag, split by spaces
check=; [ "${1:-}" != --check ] || { check=1; shift; }
out=$(cd "${1:-$(dirname "$0")/..}" && pwd)
cd "$(dirname "$0")/.."

# Writes assets/results-size.svg into the folder given, the repository root by default: lines of code, tests included, without blanks, comments, generated files or fixtures.
# With --check it writes nothing and clones nothing, and fails when the chart there shows another count for this project.
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

# Counts the tracked files matching $2 in the repository at $1: the program's lines, then those of its tests.
# A test is a file named so or below a folder of tests, and in Rust also what follows #[cfg(test)] at the end of a source file.
count() {
  git -C "$1" ls-files -z -- "$2" >"$scratch/tracked"
  folder=$1 perl -0 -lne 'my $path = "$ENV{folder}/$_"; print $path unless m{(^|/)(vendor|third_party|testdata|fixtures|grammars)/} || !-e $path' "$scratch/tracked" | LC_ALL=C xargs -0r awk '
    function finish() { if (!generated) { total += lines; tested += tests } lines = tests = block = generated = marked = 0 }
    FNR == 1 { finish(); test = FILENAME ~ /(^|\/)(tests?|__tests__)\/|[._]tests?\.[a-z]+$|(^|\/)(tests?|test_[^\/]*)\.(rs|py|c)$/ }
    { gsub(/^[ \t\r]+|[ \t\r]+$/, "") }
    (block || /^(\/\/|\/\*)/ || (FILENAME ~ /\.py$/ && /^#/)) && /Code generated|@generated/ { generated = 1 }
    block { if (at = index($0, "*/")) { block = 0; if (substr($0, at + 2) ~ /[^ \t]/) { if (test) tests++; else lines++ } } next }
    $0 == "" || /^\/\// || (FILENAME ~ /\.py$/ && /^#/) { next }
    /^\/\*/ { block = !index($0, "*/"); next }
    marked && /^(pub(\([a-z]+\))? )?mod [a-z_]+ *\{/ && !test { test = 1; lines-- ; tests++ }
    { marked = FILENAME ~ /\.rs$/ && /^#\[cfg\(test\)\]/; if (test) tests++; else lines++ }
    END { finish(); print total + 0, tested + 0 }' | awk '{ total += $1; tested += $2 } END { print total + 0, tested + 0 }'
}

own=$(count . "$code")
[ "$own" != "0 0" ] || { echo "loc: no lines of code in $code" >&2; exit 1; }
if [ -n "$check" ]; then
  shown=$(sed -n 's/.*aria-label="Lines of code: [^ ]* \([0-9]*\) and \([0-9]*\) of tests.*/\1 \2/p' "$out/assets/results-size.svg")
  [ "$shown" = "$own" ] || { echo "assets/results-size.svg shows ${shown:-no} lines of program and tests, but the tracked files hold $own: run scripts/loc.sh" >&2; exit 1; }
  exit 0
fi
# Named by the repository it was cloned from, so a clone in another folder draws the same chart, or by the folder when it has no origin.
name=$(basename -s .git "$(git remote get-url origin 2>/dev/null || pwd)")
printf '%s|%s\n' "$name" "${own/ /|}" >"$scratch/rows"
read -ra compared <<<"$others"
for other in ${compared[@]+"${compared[@]}"}; do
  read -r name files repository tag <<<"${other//|/ }"
  git clone --quiet --depth 1 --branch "$tag" "$repository" "$scratch/$name" 2>"$scratch/error" || { cat "$scratch/error" >&2; exit 1; }
  lines=$(count "$scratch/$name" "$files")
  [ "$lines" != "0 0" ] || { echo "loc: no lines of code in $name's $files" >&2; exit 1; }
  printf '%s %s|%s\n' "$name" "$tag" "${lines/ /|}" >>"$scratch/rows"
done

awk -F'|' '
  { name[NR] = $1; lines[NR] = $2; tests[NR] = $3; if ($2 + $3 > most) most = $2 + $3; label = label (NR > 1 ? ", " : "") $1 " " $2 " and " $3 " of tests" }
  END {
    printf "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 720 %d\" role=\"img\" aria-label=\"Lines of code: %s\">\n", 28 + 22 * NR, label
    print "<style>.label, .value, .title { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 } .tests { opacity: 0.45 }</style>"
    print "<text x=\"0\" y=\"16\" class=\"title\">Lines of code, program and then its tests, without blanks, comments or generated code</text>"
    for (i = 1; i <= NR; i++) {
      y = 22 + 22 * i
      printf "<text x=\"0\" y=\"%d\" class=\"label\">%s</text>\n", y, name[i]
      side = i == 1 ? "ours" : "theirs"; wide = 440 * lines[i] / most
      printf "<rect x=\"130\" y=\"%d\" width=\"%.1f\" height=\"14\" class=\"%s\"/>\n", y - 11, wide, side
      printf "<rect x=\"%.1f\" y=\"%d\" width=\"%.1f\" height=\"14\" class=\"%s tests\"/>\n", 130 + wide, y - 11, 440 * tests[i] / most, side
      printf "<text x=\"720\" y=\"%d\" text-anchor=\"end\" class=\"value\">%d + %d tests</text>\n", y, lines[i], tests[i]
    }
    print "</svg>"
  }' "$scratch/rows" >"$scratch/chart.svg"
mv "$scratch/chart.svg" "$out/assets/results-size.svg"
sed 's/|/: /; s/|/ and /; s/$/ of tests/' "$scratch/rows"
