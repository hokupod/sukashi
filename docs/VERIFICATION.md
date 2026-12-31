# 検証を再現する

[README のビルド](../README.md) を信頼済みのソース直下で実行し、同じシェルの `out` を使う。検査対象は開発コマンドごとに生成する合成例に限る。外部のプロジェクト、設定や本番のファイルを指定しない。固定された Linux x86-64 の通常権限、ローカル FS、procfs、十分な容量の一時領域を用意する。ディレクトリ検査には `openat2` が必要。対象を改変する権限を本体に付けない。

## 参照器と観測器

```sh
go vet -buildvcs=false -tags=sukashi_oracle ./...
go test -buildvcs=false -count=1 -tags=sukashi_oracle ./...
go build -buildvcs=false -trimpath -tags=sukashi_oracle -o "$out/observe" ./dev/observe
for check in reference contract entry; do
  go build -buildvcs=false -trimpath -o "$out/$check" "./dev/$check"
  go list -buildvcs=false -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' "./dev/$check"
done
"$out/reference" "$PWD/ucd" "$out/observe" "$out/sukashi"
"$out/contract" "$PWD" "$out/observe" "$out/sukashi"
```

各 `go list` の出力は対象の開発用コマンド自身だけ。参照器は元データのハッシュを独自に保持し、欠落や変更を許容しない。[検証マトリクス](ASSURANCE.md) の結果と比較する。`observe` は実際の製品のデータ構造を列挙するためのテスト用ビルドである。配布用のバイナリをビルドするときにタグを指定しない。

## 旧バイナリとの比較

旧版が別にある場合の追加試験。署名とハッシュを照合した実行物の絶対パスだけを `TRUSTED_PREVIOUS` に指定する。参照器と契約検証器は、同一の合成ツリーに対する両方の出力・終了値を独立の期待値と照合する。エラーや余計な標準エラー出力で停止する。

```sh
"$out/reference" "$PWD/ucd" "$out/observe" "$out/sukashi" "$TRUSTED_PREVIOUS"
"$out/contract" "$PWD" "$out/observe" "$out/sukashi" "$TRUSTED_PREVIOUS"
"$out/entry" -source "$PWD" -bin "$out/sukashi" -previous "$TRUSTED_PREVIOUS"
```

同一製品版と同一スキーマを比較する手順である。0.1 は改名前のスキーマを使うため対象外。

## 配布用ファイルと起動経路

この手順だけは事前に信頼したローカルの `uvx`、`uv`、`/usr/bin/python3` が必要。作業用の空ディレクトリと新しいユーザー環境を使い、対象の `.venv`、プロジェクトのキャッシュ、パス設定を引き継がない。実環境へのインストールやインデックス参照は行わない。旧版がない場合は `-previous` と値を省く。

```sh
go run -buildvcs=false ./packaging "$out/release"
cmp "$out/sukashi" "$out/release/dist/sukashi"
wheel="$out/release/dist/sukashi-0.2.0-py3-none-linux_x86_64.whl"
aliaswheel="$out/release/example-wheel/linux-x86_64/hokupod_sukashi-0.2.0-py3-none-linux_x86_64.whl"
"$out/entry" -source "$PWD" -bin "$out/sukashi" -previous "$TRUSTED_PREVIOUS" \
  -wheel "$wheel" -uvx "$TRUSTED_UVX" -uv "$TRUSTED_UV"
"$out/entry" -source "$PWD" -bin "$out/sukashi" -previous "$TRUSTED_PREVIOUS" \
  -wheel "$aliaswheel" -alias -uvx "$TRUSTED_UVX" -uv "$TRUSTED_UV"
```

`entry` は起動前に検証済みの wheel を開き、6 メンバー、実行物のバイト、メタデータ、ライセンス、RECORD を調べる。仮配布名のディレクトリは当該 1 個だけが条件。実際の呼び出しでは、直接起動、オフライン uvx と uv tool run を試す。コマンド名も配布名もモデルに選ばせない。

## 任意の Linux 観測と競合検査

以下は信頼できる `/usr/bin/strace` と `/usr/bin/prlimit` が利用可能な隔離環境だけで行う。OS の制限で使えない場合は観測未確認とする。競合検査には Go の対応する C コンパイラも必要。配布物は CGO を無効にする。

```sh
"$out/entry" -source "$PWD" -bin "$out/sukashi" -audit-only
CGO_ENABLED=1 go test -buildvcs=false -count=1 -race ./...
go test -buildvcs=false -count=1 -covermode=atomic \
  -coverprofile="$out/core.cover" ./cmd/... ./internal/... ./report ./bridge ./packagewire
go tool cover -func="$out/core.cover"
```

`-audit-only` にも `-wheel`、`-uvx`、`-uv`、必要に応じ `-alias` を追加できる。外側のランチャーでは外部接続の有無とプロセス起動数を確認する。トレースは調査用であり、モデルにも検査対象にも渡さない。

## 他の配布物を導入前に検査する

`go run -buildvcs=false ./dev/packagecheck -bin "$out/sukashi"` は配布物用 CLI の出力を独自に組み立てたバイト列と照合する。生成するのは新しいローカルの合成データだけ。作成した入力を残す方法と正常・文脈あり・照合失敗の例は [配布物の手順](PACKAGES.md) にある。追加の検証では [npm と npx のオフライン配置](DISTRIBUTION.md)、[Bun の導入判定と起動試験](BUN.md)、[固定した Action のローカル試験範囲](ACTION.md) を参照する。

同じ配布物を別の入口で比較する場合は、`package` 以降の引数を変更しない。標準出力を最大 32 KiB で受け、1 バイトでも超えたら破棄する。終了値、すべての出力バイトと標準エラーが空であることを照合する。読み取れなかった場合、想定外のプロセス終了や応答遅延も停止とする。

[Bun 1.5.0 の実機試験](BUN.md) は Linux x86-64 で外部通信を遮断して実施した。`dev/buncheck` の 5 例は直接起動と `bunx --bun` を比較する。導入判定では静的検査 7 回のうち、所見ありとロック不一致では承認記録を発行しない。残りは参照用 1 回と実際に Bun に指定するファイル 4 回。各コールバック結果と配置先を確認する。Bun はスキャナーモジュールを別の Bun プロセスで読み込む。プロジェクト由来の設定を使わない。

[2 件の更新試験](../dev/buncheck/updates_test.go) では、追加で 23 回、毎回 2 件とも実 CLI で照合した。全件導入 22 回と、1 件だけを通知した `bun add` の停止 1 回。検査前の原本から作った期待値を使い、キャッシュと配置先を別々に比較した。保存した `bun.lock` は同一版で一致し、版の変更時に変化した。うち 2 回は新しい作業場所で同一版のロックを `--frozen-lockfile` で再使用した。

## 未検証の領域

- OS が提供する権限とスナップショットの完全性。既存マウント上でフラグを観測した。マウント作成、実機での敵対的な同時変更、実プロジェクトの検査は行っていない。
- 実クライアントと MCP の完全互換、Nix ビルド、Git staged、Lefthook の導入、実際の Codex / OMP 設定、他 OS での実行。MCP は専用パイプで限定した操作のみを検証した。
- 実マルウェアの効果測定や復元は行わない。出力だけで安全性を判定して対象を自動実行しない。
- Bun の実プロジェクトや共有キャッシュ、キャッシュの内部選択、`bunx` の自動取得、GitHub ホストのランナー、実レジストリのパッケージ、キャッシュやインストーラーの拘束、実際の発行・証明は未検証。検査は列挙されたものに限る。
