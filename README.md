# sukashi（透かし）

**ソースや依存パッケージを実行する前に、見えにくい Unicode 文字を検査します。** 入力の文章やファイル名は AI に渡しません。0.2.0 を基にした開発版です。Linux x86-64 で検証しました。検査本体は Go 標準ライブラリと同梱の固定データだけで動きます。

GlassWorm に関連する不可視文字、双方向制御、私用領域、異常な制御文字などを静的に記録します。正規の日本語の異体字や絵文字は登録表と照合し、該当するものを正規用途の候補として残します。検出は悪性の確定を意味しません。検出なしでも実行の安全性は保証しません。

| 使い方 | 受け取る情報 |
|---|---|
| `sukashi -- /absolute/root` | 1 行の JSON。匿名 ID、種別、件数、最初の位置など |
| `sukashi --human -- /absolute/root` | 人専用の数値表示。ID と階層順、デバイス、inode を照合 |
| `sukashi mcp -- /absolute/root` | ローカル stdio。起動時の集計を返すツール `sukashi_scan` だけ |
| `sukashi package -- /input/notes.zip` | .tgz、.zip、対応する .whl の静的検査。配布元の照合なし |
| `sukashi package npm -- /input/package-lock.json /input/notes.tgz` | 指定した .tgz と npm の SHA-512、パッケージ名、版を照合 |
| `sukashi package uv -- /input/uv.lock /input/notes-1.0-py3-none-any.whl` | 指定した wheel の SHA-256、サイズ、ファイル名、内部メタデータを照合 |

sukashi の出力には本文、ファイル名、個別の検出文字やコードポイント、任意のエラー文を含めません。パッケージ管理ツールのログは別に扱い、AI に渡さないでください。モデルにパスを決めさせず、管理側から承認した読み取り専用のスナップショットを指定してください。

### 依存を導入する前に

別の信頼済み手順で取得した配布物を、変更不可の場所に固定してください。`package` が確認するのは列挙した配布物だけです。依存グラフ全体を許可する機能はありません。ロックも独立に承認し、インストール直前に同じバイト列を照合します。結果を見て未検査の環境やパッケージ管理コマンドを自動起動しないでください。

出力は [配布物用の固定 JSON](packagewire/schema.json) です。未知のバイナリや未対応の形式は `incomplete` になります。[対応範囲と再現例](docs/PACKAGES.md)、[Bun との連携](docs/BUN.md)、[GitHub Action](docs/ACTION.md) を参照してください。通常のファイル検査や MCP がアーカイブの中まで調べることはありません。

**Bun で 2 件のうち 1 件を更新するときも、両方を検査します。** 信頼済みのロックと 2 個の .tgz を `sukashi package npm -- "$lock" "$first" "$second"` で照合します。全件の検査完了と承認を確認できた場合だけ、新しい作業場所と空の専用キャッシュで 2 件をまとめてオフライン導入します。使う前に配置内容まで照合してください。

Linux x86-64 の Bun 1.5.0 で、[ローカル 1 件と 2 件の導入試験](docs/BUN.md) を用意しました。1 件だけを指定した `bun add` では通知が一部に限られ、判定モジュールが停止を返した後も更新版がキャッシュに残りました。既存のユーザーキャッシュには触れません。`bunx` で検査器を起動しても、他の依存の監視は有効になりません。

## 試す

配布物の外側の SHA-256、公開鍵の指紋、署名、同梱ファイルのハッシュを先に照合する。署名付きの配布物の場合は直下の `VERIFY.ja.md` を参照。ソースだけを受け取った場合は下のビルド手順を先に実行し、`tool` に作成した絶対パスを指定する。以下は検証済みの配布物直下から、空の信頼済み作業場所に自分で作った短い例だけを検査する操作。Linux のローカルファイルシステム、通常権限、信頼できる procfs と `openat2` が必要。ZIP 展開後に実行権限が残らなければ、照合後の自分のコピーにだけ実行権限を付ける。

```sh
tool="$PWD/dist/sukashi"
work="$(mktemp -d)"
printf '日本語のコメント\n' > "$work/note"
"$tool" -- "$work"
printf '日本語\343\200\200のコメント\n' > "$work/note"
rc=0
"$tool" -- "$work" || rc=$?
test "$rc" -eq 1
rc=0
"$tool" --human -- "$work" || rc=$?
test "$rc" -eq 1
```

最初は終了 0。次の例では全角空白を 1 個挟んでおり、終了 1 になります。2 回目の機械出力は次のとおりです。

```json
{"schema":"sukashi.v1","status":"findings","entries":2,"files":1,"context":1,"review":0,"suspicious":0,"issues":0,"omitted":0,"records":[{"id":2,"scope":"content","kind":"space","level":"context","count":1,"offset":9,"line":1,"column":4}]}
```

ID 2 の本文の 1 行 4 列、先頭から 9 バイトの位置で、全角空白に該当する正規用途候補を 1 件観測しました。人が同じ対象を再検査すると階層順 `0.1` が得られます。親の管理記録と一緒に確認する手順は [AI と人の分担](docs/INTEGRATION.md) にあります。

### 単発 CLI の終了値

| 終了値 | JSON の status | 読み方 |
|---|---|---|
| 0 | `clean` | 今回の対象を規定の範囲で読み切り、定義したシグナルが 0 件 |
| 1 | `findings` | 読み切った上で確認対象あり。正規用途の候補を含む |
| 2 | `incomplete` | 未検査、読み取り異常、形式不明、出力の省略、引数不備など。自動通過させない |

終了異常、タイムアウト、予期しない標準エラー、JSON の欠落・不一致もホスト側で未完了にする。書き込み失敗時は完全な JSON を届けられない。終了 2 が返せない強制終了もある。

MCP の終了 0 は通常の EOF だけを表す。ツール結果の `status` と `isError` を確認する。[初期化とツール呼出しの例](docs/INTEGRATION.md) を参照。

## 通常のファイル検査の約束

- `sukashi [--human] -- /absolute/path`。対象は通常ファイル 1 個またはディレクトリ 1 個。ファイルシステムのルート `/`、相対パス、末尾のスラッシュ、余分な区切り、ドット成分は拒否する。検査対象の既定値はなく、標準入力のソース読み込みには対応しない。
- **既定は 1 行の ASCII JSON**。対象内での連番、種別、判定、件数、最初の位置に限定する。内部での文字判定は UTF-8。標準出力は最大 32 KiB、詳細は 96 グループまで。超過時も総数を保持し、終了 2 を返す。
- 人だけが同じ凍結済み対象に対して `--human` を再実行する。ID を照合し、数値の階層順・デバイス・inode でファイルを確認する。確認用のファイル一覧や元のコードを AI に戻さない。
- 1 ファイル 4 MiB、合計 64 MiB、ルート込み 10,000 項目、深さ 32。リンク、特殊ファイル、対象直下から先のマウント越えは禁止。空ディレクトリだけの場合も未完了。
- リポジトリの ignore、設定、指示文、フックを評価しない。隠しディレクトリも対象になる。Git のオブジェクト格納領域やバイナリが混じると未完了になり得る。承認済みの読み取り専用ソーススナップショットを用意し、その範囲を明記する。
- 自動修正、展開、秘匿情報の復元、プラグイン、ネットワーク、子プロセス、実行時の外部テーブルは使わない。静的なテキスト検査に絞っている。

## 配布物と環境

Linux x86-64 は直接起動、Node、Bun、オフラインの `npx`、`bunx`、`bunx --bun`、`uvx`、`uv tool run` で確認しました。Linux arm64 はクロスビルドと包装までです。macOS と Windows は検査未対応です。[配布手順](docs/DISTRIBUTION.md) にローカルの利用例と各ランチャーの前提をまとめました。

**同名の公開成果物があります。** 名前だけで取得せず、照合済みのローカルファイルを絶対パスで指定してください。別の配布名を想定したオフライン検証例も同梱しています。実行名は常に `sukashi` です。レジストリの登録可否や権利は [公開名の調査](docs/RESEARCH.md) だけでは判断できません。

## ソースから再現する

最初に信頼済みのソース直下で固定表を生成します。生成した Go ファイルは Git に含めません。検査対象とは別の作業場所を使ってください。Go 1.27.5、Linux x86-64 で確認しました。検査、MCP、独立照合、起動テスト、wheel 作成はすべて Go 標準ライブラリで実装しています。追加の Go モジュールはありません。直接起動と次の試験には Ruby、Spinel、Python、uv、パッケージレジストリは不要です。

```sh
set -eu
umask 077
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
export GOFLAGS= GOAMD64=v1 CGO_ENABLED=0
out="$(mktemp -d)"
(cd ucd && sha256sum --strict -c ../cmd/ucdgen/SHA256SUMS)
go run -buildvcs=false ./cmd/ucdgen > "$out/tables.go"
echo "5123c803ff37e82dd9aac735ae7244ad146bea295828de214aedd7b5f67a24b0  $out/tables.go" | sha256sum -c -
if ! test -e internal/ucd/tables_gen.go; then
  (set -C; cat "$out/tables.go" > internal/ucd/tables_gen.go)
fi
cmp "$out/tables.go" internal/ucd/tables_gen.go
go test -buildvcs=false -count=1 ./...
go vet -buildvcs=false ./...
go build -buildvcs=false -trimpath -pgo=off -ldflags='-s -w -buildid=' -o "$out/sukashi" ./cmd/sukashi
go run -buildvcs=false ./dev/entry -source "$PWD" -bin "$out/sukashi"
go run -buildvcs=false ./dev/packagecheck -bin "$out/sukashi"
```

`dev/entry` は合成した通常ファイル、制限値前後の入力、リンク、FIFO と実際の stdio パイプを使います。`dev/packagecheck` は短い合成テキストから自作した配布物とロックで終了値と出力を比較します。これらの開発用コマンドは本体にリンクされません。詳細は [再検証](docs/VERIFICATION.md) を参照してください。

## 設計資料

| 目的 | 参照先 |
|---|---|
| 信頼する環境、検出の限界 | [脅威モデル](docs/THREAT-MODEL.md) |
| 正規用途、位置、上限、エラー | [仕様](docs/SPEC.md) と [JSON Schema](report/schema.json) |
| AI、Codex、OMP、CI と人の分担 | [利用設計](docs/INTEGRATION.md) と [集計処理](bridge/bridge.go) |
| 一次資料、先行ツールとの重複 | [調査](docs/RESEARCH.md) |
| 改名、開発言語の比較と移行 | [技術選定](docs/DECISIONS.md) |
| 信頼済みバイナリ、ローカル wheel と uvx | [配布手順](docs/DISTRIBUTION.md) |
| 全件照合、経験的な試験、未証明の範囲 | [検証マトリクス](docs/ASSURANCE.md) と [固定データ](ucd/README.md) |

第三者のライセンスは [Unicode](ucd/LICENSE.txt) と [Go](packaging/GO-LICENSE.txt) にあります。これらは各第三者の資材に適用されます。
