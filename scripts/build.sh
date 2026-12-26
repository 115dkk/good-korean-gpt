#!/bin/sh
# 훅 프로그램을 시스템마다 하나씩 빌드해 bin/에 넣는다. 소스와 go.mod가 같으면 어디서 빌드해도 같은 파일이 나온다.
# 윈도우 ARM은 x64용 파일을 실행한다.
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
build() {
	GOOS=${1%-*} GOARCH=${1#*-} go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o "$2" ./cmd/korean-gate
}
for system in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
	build "$system" "bin/$system/korean-gate"
done
build windows-amd64 bin/korean-gate.exe
