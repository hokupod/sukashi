# Bun の Security Scanner API と検査済み配布物の照合

[Bun の仕様](https://bun.com/docs/pm/security-scanner-api) と [公式テンプレート](https://github.com/oven-sh/security-scanner-template) の `scanner.version = "1"` と `scan({ packages })` に合わせた、小さな [判定モジュール](../adapters/bun/scanner.mjs) です。単体の `scanner` は常に固定の `fatal` を返します。検証済みの配布物とインストール対象のバイト列を別に照合できなければ、通過させないためです。

## 信頼側が用意するもの

1. 承認済みのロックと別々に固定したローカル .tgz を [`sukashi package npm`](PACKAGES.md) で検査します。終了 0、標準エラーなし、全出力の形式・件数・各項目の `bound` を確認します。列挙漏れがあれば中止します。
2. 信頼側で `approved` を作ります。各要素は `name`、`version`、`tarball`、`integrity` の 4 項目です。最後の値はロックの SHA-512 SRI です。検査結果の JSON や AI にハッシュやパッケージ名を載せる必要はありません。
3. 実際に導入する配布物を独立に選択し、その不変なバイト列から SHA-512 SRI を再計算して `selected` を作ります。フィールドは同じです。`approved` の複製では照合になりません。対象が変化せず、同じバイト列が利用されることをインストーラーの外側で担保する必要があります。
4. それぞれのレコードと配列を `Object.freeze` し、別々のオブジェクトで `createScanner(approved, selected)` に渡します。凍結は取り違えを減らすための条件です。来歴や実体の一致を証明するものではありません。信頼済みのコードで作った単純なデータだけを渡します。任意の JavaScript オブジェクトを隔離する機能はありません。

受け付けるのは 1〜8 個の重複のない名前、公開 npm レジストリの正規 URL、各成分 9 桁までの安定版です。Bun の各要求は `name`、`version`、`tarball`、`requestedRange` のみで、要求範囲も版と完全一致する必要があります。余分な項目、不足、範囲指定、未知の形式、別の URL、重複、整合性不明は停止します。URL は文字列として照合するだけで、取得、プロセス起動、ログ出力はしません。応答は空配列か、固定の説明を持つ 1 件の `fatal` だけです。

**Bun が通知する項目には integrity がありません。** API 単独では手順 3 を完結できません。既存のキャッシュ、ワークスペース、差分更新、再取得や `bunx` の実行までを制御できるとは限りません。必要な証拠を独立に確保できない環境では、インストールを止めます。対象の `bunfig.toml` や依存モジュールの自動読込みも信頼しません。

## ローカルで再現する

[ビルド](../README.md) 後のソース直下で、同じシェルの `out` と管理者が固定した Node 24 の絶対パス `TRUSTED_NODE` を使います。新規に作る合成入力だけを扱います。以下の簡易照合器はこの 1 件の期待値を固定した試験用です。実際の Bun 設定を変更しません。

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

Node 24.22.3 で契約 6 件と検査器からの受け渡しを確認しました。合成入力では一致したものだけが通過し、内容変更時と空の出力で停止しました。Bun 本体、実インストールへの介入、`bunx` での起動は未検証です。
