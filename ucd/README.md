# 固定データと更新手順

Unicode 18.0.0、IVD 2026-08-03。元データは Unicode Consortium の配布バイトをそのまま保存した。ライセンスは [Unicode License v3](LICENSE.txt)。コード生成の対象は数値だけ。表は実行ファイルへ静的に組み込む。実行時の更新確認・ファイル参照・外部コードのロードはない。

| 公開データ | 用途 |
|---|---|
| [DerivedCoreProperties.txt](https://www.unicode.org/Public/18.0.0/ucd/DerivedCoreProperties.txt) | Default_Ignorable_Code_Point |
| [PropList.txt](https://www.unicode.org/Public/18.0.0/ucd/PropList.txt) | Bidi_Control、Join_Control、Variation_Selector、Noncharacter_Code_Point |
| [DerivedGeneralCategory.txt](https://www.unicode.org/Public/18.0.0/ucd/extracted/DerivedGeneralCategory.txt) | Cc、Cf、Co、Zs、Zl、Zp |
| [StandardizedVariants.txt](https://www.unicode.org/Public/18.0.0/ucd/StandardizedVariants.txt) | 標準化された字形の組み合わせ |
| [emoji-variation-sequences.txt](https://www.unicode.org/Public/18.0.0/ucd/emoji/emoji-variation-sequences.txt) | 絵文字・テキストの表示指定 |
| [emoji-sequences.txt](https://www.unicode.org/Public/18.0.0/emoji/emoji-sequences.txt) と [emoji-zwj-sequences.txt](https://www.unicode.org/Public/18.0.0/emoji/emoji-zwj-sequences.txt) | 絵文字の複数スカラー列 |
| [IVD_Sequences.txt](https://www.unicode.org/ivd/data/2026-08-03/IVD_Sequences.txt) | 登録済み漢字異体字ペア。保存名に日付を付けた |
| [Unicode の配布条件](https://www.unicode.org/license.txt) | 取得時点の文面を含めて照合値を固定 |

## 再生成

照合値は [cmd/ucdgen/SHA256SUMS](../cmd/ucdgen/SHA256SUMS) に置き、ジェネレータにも埋め込む。信頼済みの新しいソース直下で、ビルドとテストの前に生成する。出力ファイルは Git で管理しない。

```sh
set -eu
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOFLAGS=
(cd ucd && sha256sum -c ../cmd/ucdgen/SHA256SUMS)
tmp="$(mktemp -d)"
go run -buildvcs=false ./cmd/ucdgen > "$tmp/generated.go"
echo "5123c803ff37e82dd9aac735ae7244ad146bea295828de214aedd7b5f67a24b0  $tmp/generated.go" | sha256sum -c -
if ! test -e internal/ucd/tables_gen.go; then
  (set -C; cat "$tmp/generated.go" > internal/ucd/tables_gen.go)
fi
cmp "$tmp/generated.go" internal/ucd/tables_gen.go
go test -buildvcs=false -count=1 ./cmd/ucdgen ./internal/ucd ./internal/policy
```

検証結果は 70 区間、登録ペア 31,821 組、制御または既定で無視される文字を含む照合対象の絵文字 1,836 列。全 1,114,112 符号位置で元データを別の読み方で集計した結果と比較する。入力ファイルのハッシュ不一致時は生成を中止する。

## 更新する場合

- 更新は別の信頼済み開発作業。対象ツリーやモデルから URL・ファイル名を受け取らない。公式の確定した版・日付を特定して取得し、版、ヘッダー、配布条件を確認する。
- 初回の照合値は公式 HTTPS 配布から得たバイトに対するローカル測定値。Unicode 側が署名したハッシュとは主張しない。更新時は別の信頼経路で再確認し、元データと照合値を一緒に無検証で置換しない。
- 生成器の固定パスとピン、版表示、独立した照合テスト、分類表、正常用途の回帰例を併せてレビューする。公開データにある任意の文字列を生成ソースへ差し込まない。
- 新旧の属性集合、正規の組み合わせ、判定差分、誤検出、出力仕様を点検する。生成と再ビルドを別の空ディレクトリで再確認し、新しい署名とハッシュを付ける。更新を検査実行時の動作に加えない。
