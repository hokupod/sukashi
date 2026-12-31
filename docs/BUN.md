# Bun の導入判定をローカル配布物 1 件で試す

**最初に `sukashi package npm` で検査し、承認した .tgz だけを Bun に渡します。** Bun 1.5.0 では `fatal` で導入を止めても、一時キャッシュに中身が展開されていました。事前検査を Bun のコールバックまで遅らせないでください。検査器を `bunx` から起動する手順は [配布と起動](DISTRIBUTION.md) にあります。

[Security Scanner API](https://bun.com/docs/pm/security-scanner-api) と [公式テンプレート](https://github.com/oven-sh/security-scanner-template) に沿って、[判定モジュール](../adapters/bun/scanner.mjs) は `version: "1"` と `scan({ packages })` を提供します。応答は空配列か、`sukashi-policy` の固定文を持つ `fatal` 1 件だけです。既定の `scanner` は承認材料がないため、必ず拒否します。モジュールは入力をログに出さず、ファイルの取得、通信、子プロセスの起動を行いません。

## 何を照合するか

1. 管理側でロックと配布物を別々に承認し、変更されない場所に固定します。検査対象の設定や依存を読み込まない専用環境を用意します。列挙漏れや再取得の可能性があればここで止めます。
2. [配布物 CLI](PACKAGES.md) に承認済みロックと実際に渡す .tgz の絶対パスを指定します。終了 0、標準エラーなし、全出力が [契約](../packagewire/result.go) に一致、`mode` が `npm`、対象 1 件で `bound: true` を確認します。所見あり、未完了、出力異常のいずれも自動承認しません。
3. 信頼済みロックから `name`、`version`、`tarball`（`resolved`）、`integrity`（SHA-512 SRI）の 4 項目を取り出します。承認記録とその 1 要素の配列をそれぞれ `Object.freeze` します。凍結で来歴は証明できません。AI やインストール対象から承認記録を受け取りません。
4. その配列と、専用領域に固定した `./artifact.tgz` の実バイトを `createLocalScanner(approved, stagedBytes)` に渡します。1 バイト以上 16 MiB 以下の非共有 `Uint8Array` から SHA-512 を再計算し、承認値と照合します。入力バイトは判定オブジェクトに残しません。
5. Bun には `file:./artifact.tgz` だけを指定します。実測した通知は 1 件で、`name` は承認済みの名前、`version` と `tarball` は `./artifact.tgz`、`requestedRange` は `file:./artifact.tgz` です。4 項目の不一致、余分な項目、複数件、承認の欠落は拒否します。通知のパスや URL を開きません。

**通知に integrity は含まれません。** 同じパスと名前だけでは内容を保証できません。確認中から利用終了まで同一バイト列を保つ仕組みが必要です。[試験用ホスト](../dev/buncheck/fixture.mjs) は固定した 2 ファイルだけを読み、コールバックごとに再照合します。読み取り専用の権限と前後の比較では、別の書き手による途中の変更を防ぎ切れません。保証できない環境では開始しないでください。

## Bun 本体での結果

Linux x86-64 の使い捨て環境で、通信を OS 側でも遮断しました。自作したファイルは manifest と短い本文だけです。Bun が読む設定には検証対象のモジュールだけを指定し、各試験で空のキャッシュを使いました。`bun install --offline --ignore-scripts --no-env-file --backend copyfile --no-save` の結果です。

| 条件 | Bun の終了値 | 配置先 |
|---|---|---|
| 既定の `scanner` | 1 | 未配置 |
| 承認記録と実ファイルが一致 | 0 | manifest と本文の両方が元の内容に一致 |
| 別の無害な .tgz に対する承認記録 | 1 | 未配置 |
| 承認記録がない | 1 | 未配置 |

拒否時は 3 回とも `fatal` を確認しました。負の試験でも使った配布物はすべて各自の合成ロックで先に検査済みです。実運用では照合に失敗した段階で止めます。Bun は別の Bun プロセスでモジュールを読みます。試験用の固定マーカーや Bun の標準出力・標準エラー、キャッシュ、承認記録はホストに留め、モデルに渡しません。

既存環境の更新では通知範囲が変わります。ワークスペース、キャッシュの再利用、追加の依存、`bunx` による自動取得、外部レジストリ、別の OS や Bun の版は対象外です。`bunx` を起動してもこの設定が全取得経路を保護するとは仮定できません。

## 既存のレジストリ形式をオフラインで試す

`createScanner(approved, selected)` は、管理側が独立に選んだ実体から SHA-512 SRI を再計算した `selected` と、承認済みの `approved` を比較します。両方とも 4 項目の凍結済みレコードと凍結済み配列を別々に作ります。承認配列の複製では実体を確認できません。信頼済みの単純なデータだけを渡します。任意の JavaScript オブジェクトを隔離する機能はありません。

対応するのは 1〜8 個の重複のない名前、公開 npm レジストリの正規 URL、各成分 9 桁までの安定版です。通知は上記と同じ 4 項目で、`requestedRange` も版との完全一致が必要です。URL は文字列として比較するだけです。この試験は合成した通知を使います。

[ビルド](../README.md) 後のソース直下で、同じシェルの `out` と管理者が固定した Node 24 の絶対パス `TRUSTED_NODE` を使います。以下は 1 件の期待値を固定した開発用の例です。

```sh
set -eu
probe="$(mktemp -d)"
d="$probe/fixtures"
go run -buildvcs=false ./dev/packagecheck -bin "$out/sukashi" -fixtures "$d"
env -i PATH=/usr/bin:/bin "$TRUSTED_NODE" --permission \
  --allow-fs-read="$PWD/adapters/bun" "$PWD/adapters/bun/scanner.test.mjs"
"$out/sukashi" package npm -- "$d/package-lock.json" "$d/notes.tgz" \
  > "$probe/result" 2> "$probe/diagnostic"
test ! -s "$probe/diagnostic"
env -i PATH=/usr/bin:/bin "$TRUSTED_NODE" --permission \
  --allow-fs-read="$PWD/adapters/bun" --allow-fs-read="$d" \
  "$PWD/adapters/bun/check-fixture.mjs" "$d" < "$probe/result"
```

Node 24.22.3 と Bun 1.5.0 でモジュールの 10 件をそれぞれ確認しました。合成した検査結果との受け渡しでは、一致したものだけが通過し、内容変更時と空の出力で停止しました。

## 実際の Bun 試験を再現する

[公式リリース bun-v1.5.0](https://github.com/oven-sh/bun/releases/tag/bun-v1.5.0) の Linux x64 通常版を使いました。[固定コミットの公式鍵](https://github.com/oven-sh/bun/blob/9749a871ac9f4fec0bc51eea60116890314e5e37/dockerhub/debian-slim/Dockerfile) の公開鍵部分だけを取り出し、指紋 `F3DCC08A8572C0749B3E18888EAB4D40A7B22B59` を確認しました。署名付きの `SHASUMS256.txt.asc` を検証し、署名対象の一覧、GitHub の資産ダイジェスト、実際の ZIP で次の値が一致しました。

| 対象 | 照合値 |
|---|---|
| `bun-linux-x64.zip` SHA-256 | `a88270d43012c3dd0bf41f1977af753851c383b179c889ae1dba822c43533b8e` |
| 展開した `bun` SHA-256 | `323303f7f3d43ff465f76d452a6a3a4a95c1493f76a4441b3f819f9a4e197f63` |
| `bun --revision` | `1.5.0+9749a871a` |

鍵と資産はいずれも上流の公開情報に依存します。信頼する署名者は管理側で確認してください。自動ダウンロードやグローバル導入の手順は含めません。

事前にネットワークを遮断し、`/tmp` も専用の隔離環境を用意します。信頼済みソース直下で、検証済み `bun` と同じ実行物を指す `bunx` を置いた絶対パスを `SUKASHI_BUN_DIR` に指定してください。`SUKASHI_ARTIFACTS` は [配布物の作成](DISTRIBUTION.md) で得た `dist/` と `npm/` の親の絶対パスです。試験は Go 1.27.5 で生成した固定の 0.2.0 開発版と Bun のハッシュを検証します。合わなければ停止します。

```sh
set -eu
umask 077
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
export GOFLAGS= GOAMD64=v1 CGO_ENABLED=0
export SUKASHI_BUN_DIR SUKASHI_ARTIFACTS
go test -buildvcs=false -tags=sukashi_bun -count=1 -v ./dev/buncheck
testdir="$(mktemp -d)"
cp adapters/bun/scanner.mjs adapters/bun/scanner.test.mjs "$testdir/"
mkdir "$testdir/home" "$testdir/tmp" "$testdir/cache"
(
  cd "$testdir"
  env -i PATH=/usr/bin:/bin HOME="$testdir/home" TMPDIR="$testdir/tmp" \
    BUN_INSTALL_CACHE_DIR="$testdir/cache" BUN_CONFIG_NO_TELEMETRY=1 DO_NOT_TRACK=1 \
    "$SUKASHI_BUN_DIR/bun" test --no-env-file ./scanner.test.mjs
)
```

[導入試験](../dev/buncheck/scanner_test.go) は専用設定ファイルも一時領域内で作ります。[起動試験](../dev/buncheck/bunx_test.go) は自作の 2 パッケージだけを配置し、`bunx --bun` の 5 通りの応答を直接実行と比較します。実ユーザーの設定やプロジェクトには適用しません。
