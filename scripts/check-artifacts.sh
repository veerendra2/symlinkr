#!/bin/sh
# Reports files that look like committed build output, by reading their magic
# bytes rather than guessing from size: a 3.4 MB binary and a 280 KB logo are
# both large, and only one of them is a mistake.
#
# Usage:
#   scripts/check-artifacts.sh            # every tracked file
#   scripts/check-artifacts.sh --staged   # files staged for commit

magic() {
	head -c 4 "$1" 2>/dev/null | od -An -tx1 | tr -d ' \n'
}

is_artifact() {
	case "$(magic "$1")" in
	7f454c46) return 0 ;;                    # ELF
	feedface | feedfacf | cefaedfe | cffaedfe) return 0 ;; # Mach-O
	4d5a*) return 0 ;;                       # PE
	esac
	return 1
}

if [ "$1" = "--staged" ]; then
	set -- $(git diff --cached --name-only --diff-filter=ACM)
elif [ "$#" -eq 0 ]; then
	set -- $(git ls-files)
fi

status=0
for file in "$@"; do
	[ -f "$file" ] || continue
	if is_artifact "$file"; then
		echo "committed build output: $file" >&2
		echo "add it to .gitignore, then: git rm --cached $file" >&2
		status=1
	fi
done

exit $status
