#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
unset GITHUB_OUTPUT
failures=0

check() {
  local name=$1 want=$2
  shift 2
  local got status=0
  got=$("$@" 2>&1) || status=$?
  if [ "$want" = ok ] && [ "$status" -ne 0 ]; then
    echo "FAIL ${name}: exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  elif [ "$want" != ok ] && { [ "$status" -eq 0 ] || ! grep -q -- "$want" <<<"$got"; }; then
    echo "FAIL ${name}: want failure with '${want}', exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  else
    echo "ok   ${name}"
  fi
}

expect_output() {
  local name=$1 want=$2
  shift 2
  local got
  got=$("$@" 2>&1) || true
  if grep -q -- "$want" <<<"$got"; then
    echo "ok   ${name}"
  else
    echo "FAIL ${name}: want '${want}'"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  fi
}

repo() {
  rm -rf "$work/repo" "$work/remote.git"
  git init -q --bare "$work/remote.git"
  git init -q -b develop "$work/repo"
  cd "$work/repo"
  git remote add origin "$work/remote.git"
  git commit -q --allow-empty -m init
}

version() {
  TITLE="$1" HEAD_REF="$2" COMPONENT_PREFIXES="${COMPONENT_PREFIXES:-kumi-apitools}" "$here/version.sh"
}

repo
git tag go/v0.2.0
git tag java/v0.1.0
git tag kumi-apitools/v0.9.0
check "first lockstep release starts at the highest prefixed tag" ok version "Release 0.3.0" develop
expect_output "previous is the highest prefixed tag" "previous=0.2.0" version "Release 0.2.1" develop
check "component prefixes are ignored" "not the next version" version "Release 0.10.0" develop
expect_output "without the component prefix its tag counts" "previous=0.9.0" env TITLE="Release 0.9.1" HEAD_REF=develop "$here/version.sh"
check "skipping a version fails" "not the next version" version "Release 0.4.0" develop
check "v in the title fails" "must be 'Release X.Y.Z'" version "Release v0.3.0" develop
check "pre-release fails" "must be 'Release X.Y.Z'" version "Release 0.3.0-rc.1" develop
check "feature branch fails" "comes from develop or hotfix" version "Release 0.3.0" feature/x
check "hotfix patch passes" ok version "Release 0.2.1" hotfix/fix
check "hotfix minor fails" "only the next patch" version "Release 0.3.0" hotfix/fix
git tag -a v1.2.3 -m v1.2.3
expect_output "v tags win over prefixed tags" "previous=1.2.3" version "Release 1.2.4" develop
check "major after v1.2.3" ok version "Release 2.0.0" develop
repo
expect_output "floor without tags" "previous=0.1.2" env VERSION_FLOOR="0.1.0 0.1.2 0.1.1" TITLE="Release 0.2.0" HEAD_REF=develop "$here/version.sh"
expect_output "no tags and no floor" "previous=0.0.0" version "Release 0.1.0" develop
git tag core/go/v0.1.0-snapshot.3
check "a release below the published snapshots fails" "sorts below the published snapshots" version "Release 0.0.1" develop
expect_output "the release of the snapshots' version passes" "previous=0.0.0" version "Release 0.1.0" develop
git tag -d core/go/v0.1.0-snapshot.3 >/dev/null

repo
git commit -q --allow-empty -m two
check "tags outside main fail" "only on a commit of main" env VERSION=0.3.0 "$here/tags.sh"
git push -q origin HEAD:main && git fetch -q origin
check "tags are created and pushed" ok env VERSION=0.3.0 TAG_PREFIXES="go java/" PUSH=1 "$here/tags.sh"
check "remote has the tags" ok sh -c "git ls-remote --tags origin | grep -q 'refs/tags/java/v0.3.0$' && git ls-remote --tags origin | grep -q 'refs/tags/v0.3.0$'"
check "a re-run at the same commit is a no-op" ok env VERSION=0.3.0 TAG_PREFIXES="go java/" PUSH=1 "$here/tags.sh"
git commit -q --allow-empty -m three
git push -q origin HEAD:main && git fetch -q origin
check "an existing tag at another commit fails" "already exists" env VERSION=0.3.0 "$here/tags.sh"
echo 1.4.0 >VERSION
git add VERSION && git commit -q -m version
git push -q origin HEAD:main && git fetch -q origin
expect_output "component tag from a VERSION file" "created tool/v1.4.0" env VERSION=0.4.0 COMPONENT_TAGS="tool=VERSION" "$here/tags.sh"

repo
mkdir -p a
printf 'module github.com/kumi-blocks/x\n\nrequire (\n\tgithub.com/kumi-blocks/libs/kumi-core/go v0.2.0\n\tgithub.com/other/y v0.0.0-20261215120000-abcdef123456\n)\n\nreplace github.com/kumi-labs/x/api => ./api\n' >go.mod
git add go.mod && git commit -q -m mod
check "released requirements pass" ok "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nrequire github.com/kumi-blocks/libs/kumi-core/go v0.2.1-0.20261215120000-abcdef123456\n' >a/go.mod
git add a && git commit -q -m pseudo
check "pseudo-version of a kumi-blocks module fails" "is a pseudo-version\|release that module first" "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nrequire github.com/kumi-blocks/x/b v0.1.0\n\nreplace github.com/kumi-blocks/x/b => ../b\n' >a/go.mod
git add a && git commit -q -m replace
check "replace inside the repository passes" ok "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nreplace github.com/kumi-blocks/libs/kumi-core/go => ../../libs/kumi-core/go\n' >a/go.mod
git add a && git commit -q -m replace
check "replace outside the repository fails" "points outside the repository" "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nrequire github.com/kumi-blocks/libs/kumi-core/go v0.1.0-snapshot.2\n' >a/go.mod
git add a && git commit -q -m snapshot
check "a snapshot fails a release" "not snapshots" "$here/gomod.sh"
check "a snapshot passes on develop" ok env MODE=develop "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nrequire github.com/kumi-blocks/libs/kumi-core/go v0.1.0\n\nreplace github.com/kumi-blocks/libs/kumi-core/go v0.1.0 => github.com/kumi-blocks/libs/kumi-core/go v0.1.0-snapshot.1\n' >a/go.mod
git add a && git commit -q -m replace-version
check "a replace to a snapshot fails a release" "not snapshots" "$here/gomod.sh"
printf 'module github.com/kumi-blocks/x/a\n\nrequire github.com/kumi-blocks/libs/kumi-core/go v0.1.0\n\nreplace github.com/kumi-blocks/libs/kumi-core/go => github.com/kumi-blocks/libs/kumi-core/go v0.1.1-0.20261215120000-abcdef123456\n' >a/go.mod
git add a && git commit -q -m replace-pseudo
check "a replace to a pseudo-version fails" "release that module first" "$here/gomod.sh"

if command -v go >/dev/null && command -v jq >/dev/null; then
  repo
  mkdir -p core/go auth/go
  printf 'module github.com/kumi-blocks/libs/core/go\n\ngo 1.21\n' >core/go/go.mod
  printf 'module github.com/kumi-blocks/libs/auth/go\n\ngo 1.21\n\nrequire github.com/kumi-blocks/libs/core/go v0.1.0\n\nreplace github.com/kumi-blocks/libs/core/go => ../../core/go\n' >auth/go/go.mod
  git add -A && git commit -q -m modules && git push -q origin develop
  expect_output "the first snapshot is 0.1.0-snapshot.1" "version=v0.1.0-snapshot.1" env MODE=snapshot PUSH=1 "$here/gomods.sh"
  check "the stamp requires the snapshot" ok sh -c "git show auth/go/v0.1.0-snapshot.1:auth/go/go.mod | grep -q 'core/go v0.1.0-snapshot.1'"
  check "the branch keeps its go.mod" ok sh -c "git diff --quiet HEAD && grep -q 'core/go v0.1.0$' auth/go/go.mod"
  check "the snapshot tags are pushed" ok sh -c "git ls-remote --tags origin | grep -q 'refs/tags/core/go/v0.1.0-snapshot.1$'"
  expect_output "a re-run at the same commit reuses its snapshot" "0 new tags at v0.1.0-snapshot.1" env MODE=snapshot "$here/gomods.sh"
  git commit -q --allow-empty -m next && git push -q origin develop
  expect_output "the next commit is snapshot 2" "version=v0.1.0-snapshot.2" env MODE=snapshot "$here/gomods.sh"
  check "a final outside main fails" "only from a commit of main" env MODE=final VERSION=0.1.0 "$here/gomods.sh"
  git push -q origin develop:main && git fetch -q origin
  expect_output "a final on main" "version=v0.1.0" env MODE=final VERSION=0.1.0 "$here/gomods.sh"
  git tag v0.1.0
  git commit -q --allow-empty -m after && git push -q origin develop
  expect_output "after a final the snapshots move to the next patch" "version=v0.1.1-snapshot.1" env MODE=snapshot "$here/gomods.sh"
  git checkout -q HEAD~2
  expect_output "a re-run of an old commit after a final reuses its snapshot" "0 new tags at v0.1.0-snapshot.1" env MODE=snapshot "$here/gomods.sh"
  git checkout -q develop
  git commit -q --allow-empty -m c1 && git commit -q --allow-empty -m c2 && git push -q origin develop
  expect_output "the latest commit is the next snapshot" "version=v0.1.1-snapshot.2" env MODE=snapshot "$here/gomods.sh"
  git checkout -q HEAD~1
  expect_output "an older commit after a newer snapshot tags nothing" "already has a snapshot" env MODE=snapshot "$here/gomods.sh"
  git checkout -q develop
  mkdir -p aaa/go && printf 'module github.com/kumi-blocks/libs/aaa/go\n\ngo 1.21\n' >aaa/go/go.mod
  git add -A && git commit -q -m aaa && git push -q origin develop
  expect_output "a new module numbers after the highest snapshot" "version=v0.1.1-snapshot.3" env MODE=snapshot "$here/gomods.sh"
  git commit -q --allow-empty -m unpushed
  check "a snapshot outside develop fails" "only from a commit of develop" env MODE=snapshot "$here/gomods.sh"
else
  echo "skip gomods: go or jq missing"
fi

repo
mkdir -p api/openapi api/gen
printf "api-breaking:\n\t@test -z \"\$\$BREAK\"\n" >Makefile
echo a >api/openapi/x.yaml
git add -A && git commit -q -m api && git tag v1.0.0
echo gen >api/gen/x.go
git add -A && git commit -q -m gen
check "generated code alone allows a patch" ok env PREVIOUS=1.0.0 LEVEL=patch "$here/contract.sh"
echo b >>api/openapi/x.yaml
git add -A && git commit -q -m additive
check "an additive contract change needs a minor" "at least a minor" env PREVIOUS=1.0.0 LEVEL=patch "$here/contract.sh"
check "an additive contract change in a minor passes" ok env PREVIOUS=1.0.0 LEVEL=minor "$here/contract.sh"
check "a breaking change needs a major" "at least a major" env BREAK=1 PREVIOUS=1.0.0 LEVEL=minor "$here/contract.sh"
check "a breaking change in a major passes" ok env BREAK=1 PREVIOUS=1.0.0 LEVEL=major "$here/contract.sh"
check "no previous release skips the check" ok env PREVIOUS=0.0.0 LEVEL=patch "$here/contract.sh"

repo
mkdir -p java/child
printf '<project>\n  <parent>\n    <artifactId>p</artifactId>\n    <version>0.1.0</version>\n  </parent>\n\n  <artifactId>a</artifactId>\n  <name>a</name>\n  <modules>\n    <module>child</module>\n  </modules>\n</project>\n' >java/pom.xml
printf '<project>\n  <parent>\n    <artifactId>a</artifactId>\n    <version>0.0.1</version>\n  </parent>\n  <artifactId>c</artifactId>\n  <version>0.0.1</version>\n</project>\n' >java/child/pom.xml
python3 "$here/pom-version.py" 2.0.0 java >/dev/null
check "an inherited version gets its own" ok grep -q '<artifactId>a</artifactId>' java/pom.xml
check "the project version is set, the parent kept" ok sh -c "grep -c '<version>2.0.0</version>' java/pom.xml | grep -qx 1 && grep -q '<version>0.1.0</version>' java/pom.xml"
check "a module gets the version and its parent version" ok sh -c "grep -c '<version>2.0.0</version>' java/child/pom.xml | grep -qx 2"

if command -v helm >/dev/null && command -v yq >/dev/null; then
  repo
  for c in lib app other; do
    mkdir -p "charts/$c/templates"
    printf 'apiVersion: v2\nname: %s\nversion: 0.1.0\ntype: application\n' "$c" >"charts/$c/Chart.yaml"
  done
  printf 'apiVersion: v2\nname: lib\nversion: 0.1.0\ntype: library\n' >charts/lib/Chart.yaml
  printf 'dependencies:\n  - name: lib\n    version: 0.1.0\n    repository: file://../lib\n' >>charts/app/Chart.yaml
  git add -A && git commit -q -m charts && git tag v0.1.0
  echo "# lib" >charts/lib/templates/_x.tpl
  git add -A && git commit -q -m lib
  expect_output "a library change publishes its dependents" "charts=lib:0.2.0 app:0.2.0" env MODE=release VERSION=0.2.0 PREVIOUS=0.1.0 REGISTRY=oci://localhost:1/none DRY_RUN=1 DIST="$work/dist" "$here/charts.sh"
  git checkout -q -- . && git clean -fdq
  expect_output "dev mode publishes -dev versions of the changed charts" "charts=lib:0.1.0-dev.$(git rev-parse --short=7 HEAD) app:0.1.0-dev." env MODE=dev REGISTRY=oci://localhost:1/none DRY_RUN=1 DIST="$work/dist" "$here/charts.sh"
  git checkout -q -- . && git clean -fdq
  git tag v0.2.0
  expect_output "nothing changed publishes nothing" "no chart changed" env MODE=release VERSION=0.3.0 PREVIOUS=0.2.0 REGISTRY=oci://localhost:1/none DRY_RUN=1 "$here/charts.sh"
else
  echo "skip charts: helm or yq missing"
fi

if [ "$failures" -gt 0 ]; then
  echo "${failures} failure(s)"
  exit 1
fi
echo "all release script tests passed"
