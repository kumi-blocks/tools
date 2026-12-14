#!/usr/bin/env bash
# Formats the archetype's Java templates: generate a service (block and class names as long as their
# placeholders, so line wrapping matches), run Spotless on it, then copy the sources back with the
# placeholders restored. Imports come out ordered for tech.kumi.sample; archetype-post-generate.groovy
# reorders them for the real package of each new service.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
out="$here/target/format-templates"
package=tech.kumi.sample
block=zzblockx
service_class=ZzServiceClassx
templates="$here/src/main/resources/archetype-resources"

rm -rf "$out"
make -C "$here" generate OUT="$out" BLOCK="$block" SERVICE_CLASS="$service_class" PACKAGE="$package" ARTIFACT=format-sample
(cd "$out/format-sample" && mvn -B -q spotless:apply)

for scope in main test; do
  generated="$out/format-sample/src/$scope/java/${package//.//}"
  [ -d "$generated" ] || continue
  (cd "$generated" && find . -name '*.java') | while read -r file; do
    target="$templates/src/$scope/java/${file#./}"
    target="${target//${service_class}/__serviceClass__}"
    sed -e "s/${package//./\\.}/\${package}/g" -e "s/${service_class}/\${serviceClass}/g" -e "s/${block}/\${block}/g" \
      "$generated/$file" > "$target"
  done
done
