# Bun でローカル配布物を導入・更新する前に

**最初に `sukashi package npm` で検査し、承認した .tgz だけを Bun に渡します。** Bun 1.5.0 では `fatal` で導入を止めても、一時キャッシュに中身が展開されていました。事前検査を Bun のコールバックまで遅らせないでください。検査器を `bunx` から起動する手順は [配布と起動](DISTRIBUTION.md) にあります。

[Security Scanner API](https://bun.com/docs/pm/security-scanner-api) と [公式テンプレート](https://github.com/oven-sh/security-scanner-template) に沿って、[判定モジュール](../adapters/bun/scanner.mjs) は `version: "1"` と `scan({ packages })` を提供します。応答は空配列か、`sukashi-policy` の固定文を持つ `fatal` 1 件だけです。既定の `scanner` は承認材料がないため、必ず拒否します。モジュールは入力をログに出さず、ファイルの取得、通信、子プロセスの起動を行いません。

## 2 件のうち 1 件だけを更新するとき

**更新しない 1 件も含め、両方の原本を用意してください。** 既存のユーザーキャッシュは読み取らず、削除もしません。次の手順を実装した [試験用ホスト](../dev/buncheck/updates_test.go) は、依存を持たない自作の 2 件だけを扱います。Go 本体が Bun を起動したり、プロジェクトにフックを設定したりすることはありません。

1. ネットワークを遮断した使い捨て環境に、新しい作業場所と空の専用キャッシュを用意します。`HOME`、`/tmp`、設定、上位ディレクトリも隔離します。`BUN_INSTALL_CACHE_DIR` にはその空ディレクトリの絶対パスを指定します。
2. 管理側が承認した npm v3 ロックと 2 個の .tgz を読み取り専用で固定します。`sukashi package npm -- "$lock" "$first" "$second"` に絶対パスを渡します。標準出力を 32 KiB に制限し、終了 0、標準エラーなし、[packagewire.Check](../packagewire/result.go) による全出力の検証、`mode` が `npm`、2 件とも `bound: true` と `reused: false` を要求します。承認した名前・版・SHA-512 と実ファイルの対応も個別に確認します。`bun.lock` はこの npm ロックの代わりには使えません。
3. 信頼済みの親 manifest に 2 件を `file:./artifact-1-1.0.0.tgz` と `file:./artifact-2-1.0.0.tgz` で指定します。2 件目を更新するときは版と参照先を `file:./artifact-2-1.1.0.tgz` に切り替え、承認記録も作り直します。古いファイルを上書きしません。
4. 専用の `bunfig.toml` で管理側の判定モジュールを指定し、`bun install --offline --ignore-scripts --no-env-file --backend copyfile` を実行します。信頼済みの同一版の `bun.lock` を再現するときだけ `--frozen-lockfile` を追加します。コールバックが 1 回で 2 件を照合できたことと、Bun の終了 0 を確認します。
5. まだ実行せず、`node_modules` 直下の集合と、各パッケージのファイルの種類・長さ・全バイトを管理側の期待値と照合します。期待値は検査前の原本から用意します。`.bun-tag` も照合しますが、タグやキャッシュの存在だけで承認しません。途中で誰かが書き換えられる場合や、最終配置を独立に確認できない場合は利用を止めます。

### 停止したら

| 観測した状態 | 対応 |
|---|---|
| `Incomplete local pair.` | 承認済みの 2 件のうち 1 件しか通知されていません。1 件指定の `bun add` を中止し、別の作業場所と空の専用キャッシュで両方を再検査して全件導入します。 |
| `Package verification incomplete.` | 承認記録、実バイト、要求集合の照合が成立していません。既定の `scanner` もこの応答です。入力の来歴と対象一式を管理側で再確認します。 |
| 通知なし、複数回の通知、異常終了、配置の不一致 | 作業場所と専用キャッシュをそのまま使い続けず、調査用に切り離します。根拠がそろうまで実行しません。 |

Bun のログや承認記録、ロック、ファイル名、ハッシュ、試験マーカーは AI に転送しません。AI に渡せるのは、検証を通った [配布物検査の固定 JSON](../packagewire/schema.json) だけです。この JSON が示すのは列挙した配布物の静的検査結果です。配置後の承認は管理側が別に行います。

### 2 件の照合条件

`createLocalPairScanner(approved, stagedBytes)` の `approved` は承認済みロックから取り出した `name`、`version`、`tarball`（`resolved`）、`integrity` の 4 項目を持つレコード 2 件です。各レコードと配列を `Object.freeze` します。`stagedBytes` は同じ順の非共有 `Uint8Array` 2 件の配列です。名前と SHA-512 SRI はそれぞれ異なること、各 1 バイト以上、合計 16 MiB 以下が条件です。判定モジュールが 2 件の SHA-512 を再計算します。

承認順がファイル番号 1、2 を決めます。通知順は問いません。各 `name` について `version` と `tarball` が両方とも `./artifact-番号-版.tgz`、`requestedRange` がその先頭に `file:` を付けた値のときだけ受け付けます。重複、欠落、想定外の項目を拒否し、複数の通知をつなぎ合わせません。[専用モジュール](../dev/buncheck/fixture.mjs) は決められたファイルだけを読み、通知から得たパスや URL を開きません。固定マーカーは隔離試験での呼び出し確認用です。任意のログから承認を作る機能はありません。

### Bun 1.5.0 での実測

Linux x86-64 で、manifest と短い日本語の本文だけを含む 2 件を用意しました。通常の 5 条件では初回、同一版の再導入、2 件目を 1.0.0 から 1.1.0 に更新、更新版の再導入の順で確認しました。

| 条件 | 作業場所と専用キャッシュ | 結果 |
|---|---|---|
| `fresh` | 毎回両方を新規作成 | 4 回一致 |
| `frozen` | 毎回両方を新規作成。同一版の再導入 2 回だけ保存済みロックを使用 | 4 回一致、ロック不変で再現 |
| `cache-only` | 毎回新しい作業場所で同じ専用キャッシュを使う | 4 回一致 |
| `saved-lock` | 同じ作業場所、配置先、専用キャッシュ、ロックを引き継ぐ | 4 回一致 |
| `no-save` | 同じ作業場所、配置先、専用キャッシュで `--no-save` | 4 回一致、ロックなし |
| `named-add` | ロックを保存して 2 回全件導入し、1 件を指定して `bun add` | 2 回一致。続く 1 件の通知で `fatal`、終了 1 |

全件導入は空の専用キャッシュで 12 回、前回分を含む専用キャッシュで 10 回、すべて検査した 2 件と配置内容が一致しました。更新時は引き継いだ専用キャッシュに新旧両版が残りました。1 件指定で停止した場合も、元の配置、親 manifest、ロックが保たれた一方で、専用キャッシュの展開済みデータは 2 件から 3 件に増えました。

この比較では Bun が内部でどのコピーを使ったかは分かりません。共有キャッシュ、同時書き換え、ワークスペース、推移的依存、ローカル 3 件以上、外部レジストリ、別の OS や Bun の版は未検証です。

## ローカル 1 件を照合する場合

1. 管理側でロックと配布物を別々に承認し、変更されない場所に固定します。検査対象の設定や依存を読み込まない専用環境を用意します。列挙漏れや再取得の可能性があればここで止めます。
2. [配布物 CLI](PACKAGES.md) に承認済みロックと実際に渡す .tgz の絶対パスを指定します。終了 0、標準エラーなし、全出力が [契約](../packagewire/result.go) に一致、`mode` が `npm`、対象 1 件で `bound: true` を確認します。所見あり、未完了、出力異常のいずれも自動承認しません。
3. 信頼済みロックから `name`、`version`、`tarball`（`resolved`）、`integrity`（SHA-512 SRI）の 4 項目を取り出します。承認記録とその 1 要素の配列をそれぞれ `Object.freeze` します。凍結で来歴は証明できません。AI やインストール対象から承認記録を受け取りません。
4. その配列と、専用領域に固定した `./artifact.tgz` の実バイトを `createLocalScanner(approved, stagedBytes)` に渡します。1 バイト以上 16 MiB 以下の非共有 `Uint8Array` から SHA-512 を再計算し、承認値と照合します。入力バイトは判定オブジェクトに残しません。
5. Bun には `file:./artifact.tgz` だけを指定します。実測した通知は 1 件で、`name` は承認済みの名前、`version` と `tarball` は `./artifact.tgz`、`requestedRange` は `file:./artifact.tgz` です。4 項目の不一致、余分な項目、複数件、承認の欠落は拒否します。通知のパスや URL を開きません。

**通知に integrity は含まれません。** 同じパスと名前だけでは内容を保証できません。確認中から利用終了まで同一バイト列を保つ仕組みが必要です。読み取り専用の権限と前後の比較では、別の書き手による途中の変更を防ぎ切れません。保証できない環境では開始しないでください。

### 1 件での実測

Linux x86-64 の使い捨て環境で、通信を OS 側でも遮断しました。自作したファイルは manifest と短い本文だけです。Bun が読む設定には検証対象のモジュールだけを指定し、各試験で空のキャッシュを使いました。`bun install --offline --ignore-scripts --no-env-file --backend copyfile --no-save` の結果です。

| 条件 | Bun の終了値 | 配置先 |
|---|---|---|
| 既定の `scanner` | 1 | 未配置 |
| 承認記録と実ファイルが一致 | 0 | manifest と本文の両方が元の内容に一致 |
| 別の無害な .tgz に対する承認記録 | 1 | 未配置 |
| 承認記録がない | 1 | 未配置 |

拒否時は 3 回とも `fatal` を確認しました。負の試験でも使った配布物はすべて各自の合成ロックで先に検査済みです。実運用では照合に失敗した段階で止めます。Bun は別の Bun プロセスでモジュールを読みます。試験用の固定マーカーや Bun の標準出力・標準エラー、キャッシュ、承認記録はホストに留め、モデルに渡しません。

`bunx` による自動取得は対象外です。`bunx` を起動してもこの設定が全取得経路を保護するとは仮定できません。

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

Node 24.22.3 と Bun 1.5.0 でモジュールの 15 件をそれぞれ確認しました。合成した検査結果との受け渡しでは、一致したものだけが通過し、内容変更時と空の出力で停止しました。

## 実際の Bun 試験を再現する

[公式リリース bun-v1.5.0](https://github.com/oven-sh/bun/releases/tag/bun-v1.5.0) の Linux x64 通常版を使いました。[固定コミットの公式鍵](https://github.com/oven-sh/bun/blob/9749a871ac9f4fec0bc51eea60116890314e5e37/dockerhub/debian-slim/Dockerfile) の公開鍵部分だけを取り出し、指紋 `F3DCC08A8572C0749B3E18888EAB4D40A7B22B59` を確認しました。署名付きの `SHASUMS256.txt.asc` を検証し、署名対象の一覧、GitHub の資産ダイジェスト、実際の ZIP で次の値が一致しました。

| 対象 | 照合値 |
|---|---|
| `bun-linux-x64.zip` SHA-256 | `a88270d43012c3dd0bf41f1977af753851c383b179c889ae1dba822c43533b8e` |
| 展開した `bun` SHA-256 | `323303f7f3d43ff465f76d452a6a3a4a95c1493f76a4441b3f819f9a4e197f63` |
| `bun --revision` | `1.5.0+9749a871a` |

鍵と資産はいずれも上流の公開情報に依存します。信頼する署名者は管理側で確認してください。自動ダウンロードやグローバル導入の手順は含めません。

事前にネットワークを遮断し、`/tmp` も専用の隔離環境を用意します。信頼済みソース直下で、検証済み `bun` を置いたディレクトリの絶対パスを `SUKASHI_BUN_DIR` に指定してください。試験は Go 1.27.5 で生成した固定の 0.2.0 開発版と Bun のハッシュを検証します。合わなければ停止します。

### 更新試験だけを実行する

[README のビルド](../README.md) が終わった同じシェルで `out` を使います。Node、npm、`bunx`、既存のパッケージキャッシュは使いません。

```sh
set -eu
umask 077
(
  export GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
  export GOFLAGS= GOAMD64=v1 CGO_ENABLED=0
  test -n "$SUKASHI_BUN_DIR"
  stage="$(mktemp -d)"
  mkdir "$stage/dist" "$stage/tmp"
  cp "$out/sukashi" "$stage/dist/sukashi"
  export TMPDIR="$stage/tmp" SUKASHI_ARTIFACTS="$stage" SUKASHI_BUN_DIR
  go test -buildvcs=false -tags=sukashi_bun -count=1 -v \
    -run '^TestLocalPairUpdates$' ./dev/buncheck
)
```

6 条件がすべて `PASS` になることを確認します。`checked=2 placed=2` は 22 行です。`cached=2->3` は専用キャッシュの展開済みコピー数の変化です。`stopped on partial notification` は 1 回だけで、意図どおり配置を止めた試験を表します。試験終了後は専用環境を破棄します。

### 1 件の試験と起動経路も確認する

`SUKASHI_BUN_DIR` には `bun` と同じ実行物を指す `bunx` も用意します。`SUKASHI_ARTIFACTS` に [配布物の作成](DISTRIBUTION.md) で得た `dist/` と `npm/` の親の絶対パスを指定してください。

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
