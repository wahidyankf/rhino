#!/bin/sh
set -eu

# The quick gate for the Go port: formatting, compilation, strict vet, unit
# tests with -race, unit coverage, and a binary smoke run.
# Documentation hygiene is dispatched elsewhere, as in the hippo template.
#
# Coverage floor: the repository floor is 99% over every authored production
# package: cmd, internal, and scripts. No production package is excluded;
# only generated and test-support code sits outside the measured set. The step
# packages under internal/bdd are test support that only test files import. The gate
# below pins that floor, so any regression below 99% fails the quick gate.

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "${root}"

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY \
	GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_NAMESPACE GIT_PREFIX

# Formatting covers every Go source root. gofmt and goimports must both report
# nothing; goimports groups the module's own imports as local.
set -- cmd internal scripts tests
unformatted=$(gofmt -l "$@")
if [ -n "${unformatted}" ]; then
	printf 'unformatted Go files (gofmt):\n%s\n' "${unformatted}" >&2
	exit 1
fi
unformatted=$(go tool goimports -local github.com/wahidyankf/rhino -l "$@")
if [ -n "${unformatted}" ]; then
	printf 'unformatted Go files (goimports):\n%s\n' "${unformatted}" >&2
	exit 1
fi

# Typecheck is a gate. The module must build, and vet and compile every test
# package under the integration and online build tags, so a type error in a
# tagged file fails here rather than at the suite that runs it. "-exec true" compiles
# and links every test binary without executing it: an empty -run pattern would
# still run each package's TestMain, and some of those build binaries.
go build ./...
go vet -tags=integration,online ./...
go test -run '^$' -exec true -tags=integration,online ./...

# Lint is a gate. The pinned golangci-lint (go.mod tool directive) fails on
# any finding, so warning severity and above fail this gate. Its forbidigo and
# depguard rules keep the unit tests hermetic (C21); its configuration enables
# the integration build tag, so the integration files are linted too.
go tool golangci-lint run ./...

# NilAway is a gate. The pinned tool (go.mod tool directive) traces nil flows
# across functions in this module's packages, the integration files included,
# and exits non-zero on any potential nil panic.
go tool nilaway -tags integration,online -include-pkgs=github.com/wahidyankf/rhino ./...

# Network denial (C21). The unit suite runs in a fresh network namespace when
# the host allows one. A host that refuses the namespace prints why, and the
# suite runs without it; the static network ban in the lint rules still applies.
if probe=$(unshare -rn true 2>&1); then
	deny="unshare -rn"
	echo "network denial: unit suite runs under: unshare -rn"
else
	deny=""
	echo "network denial: unavailable here, unshare -rn refused: ${probe}" >&2
	echo "network denial: unit suite runs without it; the lint rules still ban network packages" >&2
fi

# The unit suite runs with -race: a data race is a finding in this tool, not a
# flake to retry. The integration suite (tests/bdd) and the end-to-end suite
# (tests/e2e) are not part of this gate; they are the test:integration and
# test:e2e targets, so this gate means quick and nothing slower.
echo "+ ${deny:+${deny} }go test -race -count=1 ./cmd/... ./internal/... ./scripts/..."
${deny:+${deny}} go test -race -count=1 ./cmd/... ./internal/... ./scripts/...

# The architecture and layout rules run over the real tree. Those tests read
# files, so they carry the integration tag, and this gate runs them by name. A
# name that no test carries would run nothing and pass, so each must report.
echo "+ ${deny:+${deny} }go test -count=1 -tags integration -run '^TestRealTree' -v ./internal"
if ! real_tree=$(${deny:+${deny}} go test -count=1 -tags integration -run '^TestRealTree' -v ./internal); then
	printf '%s\n' "${real_tree}" >&2
	exit 1
fi
for name in \
	TestRealTreeKeepsTheDependencyRule \
	TestRealTreeKeepsTheLayout \
	TestRealTreeClockRuleJudgesEveryCore \
	TestRealTreeCommandLineStaysOffTheHost \
	TestRealTreeBehaviourLevelsCountEveryBinding \
	TestRealTreeCoverageMeasuresEveryProductionPackageAndNoStepPackage; do
	case "${real_tree}" in
	*"--- PASS: ${name} "*) ;;
	*)
		echo "the real-tree test ${name} did not run and pass" >&2
		exit 1
		;;
	esac
done

mkdir -p coverage
# The list is taken in its own step, so a failing go list stops the gate rather
# than leaving -coverpkg empty.
packages=$(go list ./cmd/... ./internal/... ./scripts/...)
measured=$(printf '%s\n' "${packages}" | grep -Ev '/internal/bdd(/|$)' | paste -sd, -)
${deny:+${deny}} go test -count=1 \
	-coverpkg="${measured}" \
	-coverprofile=coverage/unit.raw.out \
	./cmd/... ./internal/... ./scripts/... >/dev/null

# Every test binary records each measured block, so the raw profile repeats a
# block once per binary. Keep one line per block, with the highest count any
# binary recorded, so a block counts once and is covered if any run covered it.
awk 'NR == 1 { print; next }
{
	key = $1 " " $2
	if (!(key in count) || $3 + 0 > count[key] + 0) count[key] = $3
	if (!(key in order)) { order[key] = ++n; keys[n] = key }
}
END {
	for (i = 1; i <= n; i++) print keys[i] " " count[keys[i]]
}' coverage/unit.raw.out >coverage/unit.out

# The floor is compared on the exact percentage. go tool cover rounds its total
# to one decimal, so a 98.99% total would print as 99.0% and pass a whole-number
# comparison; the floor is therefore computed here from the statement counts.
total=$(awk 'NR > 1 { statements += $2; if ($3 > 0) covered += $2 }
END { printf "%.4f", 100 * covered / statements }' coverage/unit.out)
minimum=99
if awk -v total="${total}" -v minimum="${minimum}" 'BEGIN { exit !(total + 0 < minimum + 0) }'; then
	echo "unit coverage ${total}% is below the pinned ${minimum}%" >&2
	exit 1
fi
echo "unit coverage ${total}% (pinned floor ${minimum}%, repository floor 99%)"

# Binary smoke: the stamped binary answers the public contract on a fixture.
smoke=$(mktemp -d "${TMPDIR:-/tmp}/rhino-smoke.XXXXXX")
trap 'rm -rf -- "$smoke"' EXIT HUP INT TERM
go build -o "${smoke}/rhino" ./cmd/rhino
mkdir -p "${smoke}/repo/config"
printf 'schema: rhino/repo-config/v2\npolicies:\n  conventions:\n    emoji:\n      prohibited:\n        - glob: "**/*.json"\n' >"${smoke}/repo/repo-config.yml"
printf '{"emoji": "\360\237\246\217"}\n' >"${smoke}/repo/config/a.json"
if (cd "${smoke}/repo" && "${smoke}/rhino" version --json | grep -q '"schemaVersion":1'); then
	:
else
	echo "version --json shape broken" >&2
	exit 1
fi
if (cd "${smoke}/repo" && "${smoke}/rhino" convention emoji validate 2>/dev/null); then
	echo "emoji finding was not reported" >&2
	exit 1
fi
trap - EXIT HUP INT TERM
rm -rf -- "${smoke}"

# The static behaviour check runs last, as test:quick requires (C14). It reads
# the corpus and its bindings, and runs no test.
go run ./cmd/rhino behaviour coverage validate
