#!/usr/bin/env bash
set -euo pipefail

dir="${API_GO_DIR}"
if [ ! -f "${dir}/go.mod" ]; then
  echo "generate-go: ${dir}/go.mod not found" >&2
  exit 1
fi
module="$(sed -n 's/^module //p' "${dir}/go.mod")"
root="$PWD"

find "$dir" -name '*.pb.go' -delete

if [ -n "${API_PROTO_DIR}" ]; then
  buf generate "${API_PROTO_DIR}" --template "{\"version\":\"v2\",\"clean\":false,\"plugins\":[
    {\"local\":\"${API_BIN}/protoc-gen-go\",\"out\":\"${dir}\",\"opt\":\"module=${module}\"},
    {\"local\":\"${API_BIN}/protoc-gen-go-grpc\",\"out\":\"${dir}\",\"opt\":\"module=${module}\"}]}"
fi

for spec in ${API_OPENAPI}; do
  config="oapi-codegen.$(basename "$spec")"
  if [ ! -f "${dir}/${config}" ]; then
    echo "generate-go: ${dir}/${config} not found for ${spec}" >&2
    exit 1
  fi
  output="$(sed -n 's/^output: *//p' "${dir}/${config}")"
  mkdir -p "${dir}/$(dirname "$output")"
  (cd "$dir" && "${API_BIN}/oapi-codegen" -config "$config" "${root}/${spec}")
done

(cd "$dir" && GOWORK=off go mod tidy)
