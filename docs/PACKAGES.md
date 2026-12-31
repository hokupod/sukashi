# 他のパッケージを導入前に調べる

対象は、別の信頼済み手順で取得し固定した配布ファイルです。依存の取得やインストールは検査器に行わせません。検査が終わるまで、対象のパッケージ管理コマンド、ビルド、スクリプト、Python 環境、プロジェクトの設定を起動しません。

## 入口と判定

各コマンドは絶対パスの引数だけを受け取ります。通常の `sukashi --` と起動時集計だけを渡す MCP は従来のままです。

| コマンド | この実行が評価する範囲 |
|---|---|
| `sukashi package -- /input/fixture.zip` | 指定した .zip、.whl、.tgz の対象テキスト。取得元との照合なし |
| `sukashi package npm -- /input/package-lock.json /input/fixture.tgz` | 明示した .tgz と npm の固定エントリ、内部の名前と版 |
| `sukashi package uv -- /input/uv.lock /input/fixture-1.0-py3-none-any.whl` | 明示した wheel と uv の固定エントリ、内部の名前と版 |

配布物は 1〜8 個の絶対パスで列挙します。`listed_artifacts` が示す範囲はその一覧だけです。全依存を制御するには、信頼側が解決した全対象と列挙した全対象を照合し、実際にインストールする**同じバイト列**を再照合します。ロックファイル自体の承認や署名検証も信頼側の責任です。検査後の再取得、キャッシュ差し替え、ビルドによる生成物はこの判定に含めません。

- 0 は対象の列挙範囲で検査が完了し、対象の信号がなかった場合だけです。導入の安全性を認定しません。
- 1 は正規の異体字・絵文字などの文脈付き記録を含む検出です。悪性の確定ではありません。自動承認しません。
- 2 は未完了です。処理失敗、未知の形式、読めない項目、上限、明細の省略、ロック照合失敗も停止させます。応答が壊れた場合や時間切れも、呼出元が停止します。

## どこで何を制限するか

1. 管理側が別の読み取り専用領域にスナップショットを固定します。Linux の通常ファイルに限定し、従来の `openat2`、リンク拒否、同一ファイルの再確認を使います。先に確認した名前を後から開き直して信用しません。
2. 最大 8 配布物、圧縮入力合計 16 MiB、ロック 1 MiB、メンバー 2,048 件、1 件 4 MiB、内容合計 64 MiB を上限にします。構造や圧縮ストリームにも上限を設けます。壁時計、CPU、メモリ、出力チャネルの最終的な強制は親の隔離環境で行います。
3. 構造と整合性を検証しながら、上限付きでメモリ内だけで伸長します。ディスクに展開しません。暗号化された項目や入れ子のアーカイブは検査できません。実行、スクリプト解釈、不可視文字列の復元、外部プログラムの呼び出しは行いません。対応する狭い形式以外は未完了です。
4. パスを補正して受理しません。絶対パス、区切りの混在、空・ドット要素、衝突、ファイルとディレクトリの矛盾、リンク・特殊項目は拒否します。名前は合計 255 バイト、深さ 32 までです。正規化の同値性を判断し切れない文字集合も未完了にします。本文の Unicode 適用範囲は変えません。
5. 既知のテキスト形式に絞って [静的分類](SPEC.md) を再利用します。未知のバイナリや未対応の符号化を検査済みテキストとして扱いません。インストールやインタープリタ起動時に処理され得るメタデータは別に注意を促します。ファイル種別の偽装を一般に識別できるわけではありません。
6. AI へは `sukashi.package.v1` の固定データだけを渡します。引数順と格納順を使う数値 ID、件数、判定、固定理由、本文での最初の数値位置だけです。ファイル名、パッケージ名、版文字列、URL、ハッシュ、原文、動的エラーは渡しません。出力は 32 KiB 以内です。人が確認する場合も、固定した同一配布物の格納順を信頼済み環境で照合します。
7. npm は強い SRI、uv は wheel の SHA-256 を実際の読取バイトから再計算します。未対応のロック構文、重複、曖昧な照合、ソースビルドは通過させません。キャッシュは同一プロセスの同一検査内だけです。配布物の SHA-256、形式、スキャナー、ポリシー、Unicode、IVD が同じ場合に限って内容検査を再利用し、各入力の読み取りと照合は省略しません。

## 対応する形式

| 入力 | 受け付ける主な条件 |
|---|---|
| [tgz](../internal/container/tgz.go) | gzip は 1 ストリーム。素の USTAR の通常ファイルとディレクトリのみ。ヘッダー、サイズ、ゼロ埋め、終端、チェックサムを確認。PAX、GNU 拡張、追加ストリームは未対応 |
| [zip](../internal/container/zip.go) | 単一ディスクの連続した ZIP32。Store と DEFLATE。ローカルと中央のヘッダー、格納順、名前、長さ、CRC と終端を照合。ZIP64、コメント、未知の属性・拡張は未対応 |
| [wheel](../internal/artifact/wheel.go) | 上の ZIP 条件に加え、正規化した名前と版を持つ `py3-none-any`、Wheel-Version 1.0、単一の .dist-info、METADATA 2.1〜2.5 の限定した単行形式、WHEEL と RECORD が必要。RECORD 自身以外は全ファイルの SHA-256 とサイズを照合。ネイティブ拡張や複数タグは未対応 |
| [package-lock.json](../internal/pins/npm.go) | v3、ルートあり、最大 4,096 依存。公開 npm レジストリの定型 URL、安定版 X.Y.Z、単一の正規 SHA-512 SRI。同じ名前・版に異なるダイジェストがあれば停止。配布物内の `package/` と `package/package.json` を確認。エイリアス、リンク等は未対応 |
| [uv.lock](../internal/pins/uv.go) | version 1、revision は省略または 1〜3。PyPI の決まった URL と項目順、サイズ、SHA-256、対象 wheel 名、名前・版を照合。仮想ルートは最大 1。sdist の宣言は書式だけ確認し、検査対象にも導入候補にも採用しない。マーカー付き依存などは未対応 |

正規の配布物でも `incomplete` になります。一般の TOML・JSON スキーマ検証器、依存解決器、インストーラーを再現するものではありません。ロックは列挙したファイルの同一性照合にだけ使い、ロック自体の Unicode 検査は別に `sukashi --` で行います。wheel の RECORD やアーカイブの CRC は配布者の認証には使えません。[PyPA の wheel 仕様](https://packaging.python.org/en/latest/specifications/binary-distribution-format/) も参照してください。

[名前の許容範囲](../internal/artifact/name.go) は ASCII の一部、ひらがな・カタカナの一部、基本漢字と拡張 A です。英字の大小による衝突と暗黙の親ディレクトリも確認します。分解した濁点や異体字指定を含む名前などは補正せずに停止します。本文では登録済みの異体字や絵文字を文脈付きで記録します。

## 結果と人の確認

- [JSON Schema](../packagewire/schema.json) と [`packagewire.Check`](../packagewire/result.go) を用意しました。`items[].id` は指定順、`unicode.records[].id` はディレクトリを含む格納順で、ともに 1 始まりです。位置はファイル先頭からのバイト数と 1 始まりの行・列です。人は信頼側で保管した一覧と同じ配布物の格納順を照合します。元の一覧はモデルや端末に出しません。
- `bound` は指定したロックとの一致、`reused` はこの呼び出しの中で合致した検査結果の再利用を示します。ロック付きかつ `clean` の場合だけ保存します。キーには配布物の SHA-256、形式、検査器 0.2.0、ポリシー `package-1`、Unicode 18.0.0、IVD 2026-08-03 を含めます。再利用時も件数・容量を消費します。別プロセスには引き継ぎません。
- `startup` は起動や導入に影響し得るファイルの数です。`.pth`、`.start`、`sitecustomize.py`、`usercustomize.py`、`.npmrc`、`binding.gyp` と [一部の npm ライフサイクル項目](../internal/pins/manifest.go) を数えます。中身を実行せず、存在だけで確認対象にします。全起動経路の列挙はできません。
- 未対応の拡張子や符号化は `uninspected` を増やします。構造やロックが不正な場合は項目の `problem` または全体の `error` で停止し、部分的な本文検査を成功として返しません。本文の明細は配布物ごとに最大 96 グループです。応答全体が 32 KiB を超える場合は `output_limit` だけを示す固定の未完了応答に切り替えます。

## 合成データで試す

[ビルド](../README.md) 後のソース直下で同じシェルの `out` を使います。ここで作成するのは短いテキストだけを入れたローカルの例です。導入や解決を行うコマンドは起動しません。

```sh
set -eu
d="$(mktemp -d)/samples"
go run -buildvcs=false ./dev/packagecheck -bin "$out/sukashi" -fixtures "$d"
"$out/sukashi" package -- "$d/plain.zip"
"$out/sukashi" package npm -- "$d/package-lock.json" "$d/notes.tgz" "$d/notes.tgz"
"$out/sukashi" package uv -- "$d/uv.lock" "$d/sukashi_sample-1.0.0-py3-none-any.whl"
rc=0
"$out/sukashi" package -- "$d/Visible instructions.zip" || rc=$?
test "$rc" -eq 1
rc=0
"$out/sukashi" package npm -- "$d/package-lock.json" "$d/different.tgz" || rc=$?
test "$rc" -eq 2
```

同じ入力を 2 回指定した npm の例では、2 項目目だけが `reused: true` です。次の wheel も照合が通ります。続く例は登録済み異体字を `context` として記録し、最後の例はロックと異なる内容を `binding` で止めます。

## パッケージ管理側の役割

- [npm の lock](https://docs.npmjs.com/cli/v11/configuring-npm/package-lock-json/) は `packages` に `resolved` と `integrity` を持ちます。[npm ci](https://docs.npmjs.com/cli/v11/commands/npm-ci/) のインストールや [ライフサイクル](https://docs.npmjs.com/cli/v11/using-npm/scripts/) の前に検査します。`--ignore-scripts` だけでは利用者が起動したプログラムの安全性を保証できません。[npx](https://docs.npmjs.com/cli/v11/commands/npx/) はローカルにないものを npm キャッシュへ導入する場合があります。
- [uv のオプション](https://docs.astral.sh/uv/reference/cli/) の `--no-build` でも以前にビルドされたキャッシュの再利用があり得ます。[Python site](https://docs.python.org/3/library/site.html) は起動時に `.pth` などを処理します。未検査の環境を interpreter として使いません。wheel の静的検査だけでソース配布を承認しません。
- [Bun の仕様](https://bun.com/docs/pm/security-scanner-api) と [公式のひな形](https://github.com/oven-sh/security-scanner-template) では `scanner.version` と `scan` を持つモジュールを使います。`name`、`version`、`requestedRange`、`tarball` だけでは実体の一致を証明できません。[ローカル 1 件と 2 件の実測](BUN.md) では `fatal` で配置を止めても専用キャッシュに展開済みの本文が残りました。1 件だけを更新する場合も全件を事前検査し、配置後に各ファイルを照合します。通知不足や根拠の欠落があれば停止します。Bun のキャッシュの使用状況は `items[].reused` からは分かりません。
- [Safe Chain](https://github.com/AikidoSec/safe-chain) や既知の名前・バージョンを扱う actions-npm-scanner と併用できます。本検査は既知リストを提供しません。将来のローカルレジストリでは、検査した同じオブジェクトだけを返す仕組み、認証の分離、キャッシュの無効化、外部への直接取得を防ぐ管理側の制約を別途検証します。ここではサーバーを起動しません。
