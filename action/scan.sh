# The runner owns the action checkout, toolchain, temp root and expected hash.
# Accept no command, build option or working directory from the target.
set -euo pipefail
umask 077
ulimit -c 0
exec 2>/dev/null
work=
finish() {
  code=$?
  trap - EXIT
  if [[ -n $work ]]; then
    /usr/bin/rm -rf -- "$work" || code=2
  fi
  if [[ $code != 0 ]]; then
    echo 'sukashi stopped'
    exit 2
  fi
  echo 'sukashi check passed'
}
trap finish EXIT

[[ $# == 10 ]] || exit 2
source_dir=$1 repo=$2 ref=$3 tmp=$4 go=$5 pin=$6 binary=$7 mode=$8 target=$9 lock=${10}
[[ $repo == hokupod/sukashi && $ref =~ ^[0-9a-f]{40}$ && $pin =~ ^[0-9a-f]{64}$ ]] || exit 2
[[ $source_dir == /* && $tmp == /* && $tmp != / && $go == /* && $target == /* ]] || exit 2
[[ -d $tmp && -x $go && -f $go && -d $source_dir ]] || exit 2
case "$mode" in
  source) [[ -z $lock ]] || exit 2; args=(-- "$target") ;;
  inspect) [[ -z $lock ]] || exit 2; args=(package -- "$target") ;;
  npm|uv) [[ $lock == /* ]] || exit 2; args=(package "$mode" -- "$lock" "$target") ;;
  *) exit 2 ;;
esac

work=$(/usr/bin/mktemp -d -- "$tmp/sukashi.XXXXXXXX")
cd "$source_dir"
export HOME="$work" TMPDIR="$work" GOCACHE="$work/cache" GOPATH="$work/go"
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
export CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0
[[ $("$go" env GOOS) == linux ]] || exit 2
"$go" build -buildvcs=false -mod=readonly -trimpath -pgo=off -o "$work/check" ./dev/actioncheck >/dev/null
if [[ -n $binary ]]; then
  [[ $binary == /* && -f $binary && ! -L $binary && -x $binary ]] || exit 2
  /usr/bin/install -m 0500 -- "$binary" "$work/sukashi"
else
  /usr/bin/mkdir "$work/source"
  /usr/bin/cp -R -- go.mod bridge cmd internal packagewire report ucd "$work/source/"
  cd "$work/source"
  "$go" run -buildvcs=false -mod=readonly ./cmd/ucdgen > internal/ucd/tables_gen.go
  echo '5123c803ff37e82dd9aac735ae7244ad146bea295828de214aedd7b5f67a24b0  internal/ucd/tables_gen.go' | /usr/bin/sha256sum --strict -c - >/dev/null
  "$go" build -buildvcs=false -mod=readonly -trimpath -pgo=off -ldflags='-s -w -buildid=' -o "$work/sukashi" ./cmd/sukashi >/dev/null
fi
cd "$work"
printf '%s  sukashi\n' "$pin" | /usr/bin/sha256sum --strict -c - >/dev/null
(
  ulimit -f 64
  /usr/bin/timeout --kill-after=5 60 ./sukashi "${args[@]}"
) >capture 2>diagnostic || exit 2
[[ ! -s diagnostic ]] || exit 2
./check "$mode" <capture >/dev/null
