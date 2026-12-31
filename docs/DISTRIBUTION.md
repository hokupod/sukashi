# 配布と起動

## 選択肢

| 経路 | 実行時の要件 | 試した範囲と使い分け |
|---|---|---|
| 直接バイナリ | 検証済みの静的 Go 実行物、Linux、procfs、対応するローカル FS、`openat2` | **推奨**。AI や CI の実行境界を最小にできる。Linux x86-64 で試験。Linux arm64 はクロスビルドのみ |
| ローカル wheel ＋ uvx | 同じ実行物に加え、検証したローカル wheel、uvx / uv、ローカル Python、専用の一時領域 | **動作確認済み**。既に uv を使う開発者向け。パッケージの取得・ソースビルドなしで起動。検査本体は Python に依存しない |
| ローカル npm パッケージ | 検証したランチャーと対応する OS / CPU 用パッケージ、固定した Node と npm | Linux x86-64 で Node 直接とオフライン npx を確認。Bun と bunx は未検証 |
| Nix | 組織が固定して既に監査した nixpkgs と Go、ビルド環境 | [default.nix](../default.nix) は引数で pkgs を受け取る参考式。環境に Nix がないため評価・ビルドは未確認 |
| レジストリや MCP からの自動取得 | 外部レジストリ、配布主体と更新経路の検証 | 将来案。PyPI、RubyGems、MCP Registry への登録や公開はしていない |

[uv の公式説明](https://docs.astral.sh/uv/concepts/tools/) は Python パッケージのバイナリスクリプトにも対応する。[wheel 仕様](https://packaging.python.org/en/latest/specifications/binary-distribution-format/) の `.data/scripts/` に検証済みの実行物を置いた。[Ruff](https://github.com/astral-sh/ruff) は Rust 製、[shellcheck-py](https://github.com/shellcheck-py/shellcheck-py) は外部の実行物を Python パッケージとして使う先例。各実装のインストール方式と当試作が同一とは限らない。


## オフライン uvx

外側の SHA-256、署名、同梱ファイルのチェックを済ませ、信頼済みの配布物直下から実行する例。あらかじめ信頼する uvx の絶対パスを管理側で固定する。`/usr/bin/python3` もホストで確認済みのものを使う。入力はここでは合成テキスト 1 個だけ。

```sh
wheel="$PWD/dist/sukashi-0.2.0-py3-none-linux_x86_64.whl"
sandbox="$(mktemp -d)"
mkdir "$sandbox/input" "$sandbox/home" "$sandbox/tmp" "$sandbox/cwd"
printf '日本語\n' > "$sandbox/input/note"
(
  cd "$sandbox/cwd" || exit 2
  env -i PATH=/usr/bin:/bin HOME="$sandbox/home" TMPDIR="$sandbox/tmp" \
    "$TRUSTED_UVX" --offline --no-index --no-config --no-env-file \
    --no-build --no-python-downloads --no-managed-python --no-cache \
    --isolated --quiet --python /usr/bin/python3 \
    --from "$wheel" sukashi -- "$sandbox/input"
)
```

同じ固定引数で `uv tool run` の起動も確認した。MCP では末尾の `sukashi -- "$sandbox/input"` を `sukashi mcp -- "$sandbox/input"` として、[専用パイプ](INTEGRATION.md)を使う。ランチャーは検査対象の親ディレクトリから起動しない。プロジェクト設定や `.env`、Python のパスやキャッシュを引き継がず、ネットワークも OS 側で止める。ローカルファイルの検証済みパスをそのまま渡す。名前だけの起動、latest、自動インストール、起動時のソースビルド、対象側の依存解決は使わない。ホストが出す準備・失敗ログは AI に転送しない。

配布名は `sukashi`、バージョンは `0.2.0`。x86-64 では `py3-none-linux_x86_64`、Linux arm64 の実行未検証版では `py3-none-linux_aarch64`。OS/CPU の一致だけでは必要なカーネル機能の存在までは保証できない。wheel に入るのは実行物、WHEEL、METADATA、RECORD とライセンス 2 件。Python モジュール、エントリポイントのシム、任意のインストール処理、実行時ダウンローダーは入っていない。RECORD は内部整合性のためのもので、配布者の認証には使えない。

再検証した uvx 0.13.9 は uv と Python を別プロセスとして実行した。オフライン確認で外部通信は観測しなかったが、一時領域やローカル IPC を使うランチャーが増える。プロセス起動そのものを厳しく制限する構成では検証済みのバイナリを直接起動する。

## オフラインでビルドする

[README の手順](../README.md) でテーブル照合を済ませる。信頼済みソース直下から [Go の配布用コマンド](../packaging/main.go) を実行する。指定先はまだ存在しない絶対パスを使う。

```sh
base="$(mktemp -d)"
go run -buildvcs=false ./packaging "$base/artifacts"
go run -buildvcs=false ./packaging "$base/rebuild"
diff -rq "$base/artifacts" "$base/rebuild"
```

このコマンドはローカルの Go コンパイラで Linux amd64 と arm64 をビルドする。対象のソースを受け取る機能も、外部バイナリを任意に包む引数もない。CPU、ELF 形式、動的セクションとインタプリタの不在を確認してから、同じバイト列で [wheel](../packaging/wheel.go) を作る。順序、タイムスタンプ、モード、RECORD の計算を固定した。出力は新規ディレクトリだけ。途中失敗した出力を配布しない。

| 生成先 | 内容 |
|---|---|
| `dist/` | Linux x86-64 版と wheel |
| `dist/linux-arm64/` | Linux arm64 版と wheel。クロスビルドと内容確認のみ |
| `example-wheel/linux-x86_64/` | 同じバイナリを別の仮配布名で包んだ wheel 1 個 |
| `npm/` | 固定バージョンのランチャーと Linux x64 / arm64 のパッケージ。3 個ともローカル試験用 |

配布物を持っている場合は、署名を検証した後に各ディレクトリを `diff -rq` で照合する。署名時のマニフェストはすべての配布ファイルを対象とし、wheel 内の RECORD とは独立する。

macOS と Windows の amd64 / arm64 は、未対応の旨を返すコードのコンパイルだけを確認した。検査機能、実機動作、wheel は未対応。Linux arm64 の実行や uvx は未検証。

## Nix と次の配布段階

[buildGoModule の説明](https://nixos.org/manual/nixpkgs/stable/#sec-language-go) を参考に、外部 Go モジュールなしの構成を用意した。対象リポジトリの Nix 式を評価しない。監査済みの固定 nixpkgs を呼出側から明示して、信頼済みソースだけを入力にする。Nix のサンドボックスで procfs や syscall が使えない場合は制約を弱めず、チェックできる別の検証環境を選ぶ。この試作は flake やロックの自動生成を行わない。

将来の配布では OS/CPU ごとに実機検証、カーネル条件、再現ビルド、依存・告知文書、配布主体の長期署名鍵、更新の失効・ロールバック手順を整備する。照合済みの固定版だけを使い、更新確認は別の管理工程で行う。PyPI などの登録はその後の判断とする。

## 配布名と実行名を分ける場合

実行名は `sukashi`、ローカル MCP ツール名は `sukashi_scan` に固定する。開発用の包装処理だけが配布メタデータを選ぶ。`hokupod-sukashi` は分離を確認するための仮の配布名。権利者、公開予定名、取得可能な名前を表さない。MCP Registry の識別子も未定。ローカル検証用 wheel と仮名の見本の実行ファイルはバイト単位で一致する。

配布物の `example-wheel/linux-x86_64/` に検証用 wheel を 1 個だけ置いた。スクリプト名は `.data/scripts/sukashi` のまま。ハイフンは wheel のファイル名でアンダースコアになる。通常は冒頭の絶対パス指定を使う。名前による選択を確認するときだけ、署名照合済みの当該 1 ファイルしか置かない変更不可のディレクトリを使い、外部のインデックスを無効にしてバージョンを固定する。次は配布物直下での合成例。

```sh
pool="$PWD/example-wheel/linux-x86_64"
trial="$(mktemp -d)"
mkdir "$trial/input" "$trial/home" "$trial/tmp" "$trial/cwd"
printf '日本語\n' > "$trial/input/note"
(
  cd "$trial/cwd" || exit 2
  env -i PATH=/usr/bin:/bin HOME="$trial/home" TMPDIR="$trial/tmp" \
    "$TRUSTED_UVX" --offline --no-index --no-config --no-env-file \
    --no-build --no-python-downloads --no-managed-python --no-cache \
    --isolated --quiet --python /usr/bin/python3 --find-links "$pool" \
    --from 'hokupod-sukashi==0.2.0' sukashi -- "$trial/input"
)
```

## ローカルの npm ランチャー

[包装処理](../packaging/npm.go) は `private: true` の `@hokupod/sukashi` と、同じ版の `@hokupod/sukashi-linux-x64`、`@hokupod/sukashi-linux-arm64` を作ります。いずれも仮名です。インストールスクリプトはなく、依存は同じ版に固定したプラットフォーム別の optionalDependencies だけです。裸の npm 名は別の製品が使用しています。レジストリ取得や名前だけの実行は行いません。

[ランチャー](../packaging/launcher.cjs) はスコープ直下に並べた同じ版のパッケージだけを使います。各 manifest と実行物のサイズ・SHA-256、通常ファイル、権限、配置を確認してから、固定した絶対パスで Go 実行物を呼び出します。シェル、ネットワーク、PATH 上の別の検査器への切替はありません。ランチャー自体、親ディレクトリ、Node、npm、インストール済みファイルの不変性は管理側で担保してください。確認から起動までの差し替えを防ぐ仕組みはランチャーにありません。

以下は署名とハッシュを確認済みの**自作した配布物のみ**を新しい一時領域に配置し、合成テキストを読む例です。`TRUSTED_NODE_DIR` は事前に固定・検証した Node、npm、npx があるディレクトリの絶対パスです。対象のプロジェクト、依存、設定、ユーザーのキャッシュは使いません。環境側でも外部接続を止めます。

```sh
set -eu
umask 077
pkg="$PWD"
stage="$(mktemp -d)"
mkdir "$stage/home" "$stage/tmp" "$stage/cache" "$stage/input"
printf '日本語\n' > "$stage/input/note"
env -i HOME="$stage/home" TMPDIR="$stage/tmp" PATH="$TRUSTED_NODE_DIR:/usr/bin:/bin" \
  LANG=C LC_ALL=C npm_config_cache="$stage/cache" npm_config_offline=true \
  npm_config_userconfig=/dev/null npm_config_globalconfig="$stage/empty" \
  npm_config_update_notifier=false npm_config_ignore_scripts=true \
  npm_config_audit=false npm_config_fund=false npm_config_progress=false \
  pkg="$pkg" stage="$stage" node="$TRUSTED_NODE_DIR" \
  /bin/bash --noprofile --norc -eu <<'TEST'
cd "$stage"
printf '%s\n' '{"name":"isolated-sukashi-test","version":"1.0.0","private":true}' > package.json
"$node/npm" install --offline --ignore-scripts --no-audit --no-fund \
  --no-package-lock --save-exact "$pkg/npm/hokupod-sukashi-linux-x64-0.2.0.tgz" \
  "$pkg/npm/hokupod-sukashi-0.2.0.tgz" > install.log 2> install.err
test ! -s install.err
cmp "$pkg/dist/sukashi" node_modules/@hokupod/sukashi-linux-x64/sukashi
"$pkg/dist/sukashi" -- "$stage/input" > direct
"$node/node" node_modules/@hokupod/sukashi/launcher.cjs -- "$stage/input" > via-node
"$node/npx" --offline --no --ignore-scripts @hokupod/sukashi@0.2.0 -- "$stage/input" > via-npx
cmp direct via-node
cmp direct via-npx
TEST
```

Node 24.22.3 と npm / npx 11.19.1 を使いました。`npx` 自体はランチャーが始まる前に解決やシェル起動を行い得ます。信頼する専用領域・環境と別のログ処理が必要です。AI での利用には、検査済みの実行物を直接起動し、[出力の契約を検証](INTEGRATION.md) する構成を推奨します。Bun の互換 API や配置が一致するかは未確認です。[Bun 用ポリシー](BUN.md) のテストとも区別してください。
