# 判定と出力の仕様 v1

## 入力と終了判定

単発 CLI では 1 回につき信頼側から指定した正規形の絶対パス 1 個を受け取る。ルートの basename と、実際に訪問した子の各 basename、読めた通常ファイルの本文を検査する。親ディレクトリ名は対象外。対象ファイルの拡張子で除外しない。

| 条件 | 値 | 超過時の扱い |
|---|---:|---|
| 1 ファイル | 4,194,304 bytes | `file_limit`。本文を読まない |
| 合計 | 67,108,864 bytes | `total_limit`。読めない項目を記録。読み取りを試みた時点で宣言サイズを消費する |
| ルート込みの項目数 | 10,000 | `entry_limit`。兄弟全体を収められないディレクトリでは列挙を打ち切り、以後の訪問を停止 |
| 深さ | ルート 0、最大 32 | 深さ 32 で子があれば親に `depth_limit` |
| パス | ルートの絶対パス、子のルート相対パスが各 4,095 bytes。各名前は 255 bytes | 引数違反は `usage`、子の超過は `path_limit` |
| 明細・出力量 | 最大 96 グループ、JSON 32,768 bytes、人向け 65,536 bytes | 超過分は集計し `omitted` に加算。直列化の検証失敗時は固定エラー |

**優先順位は未完了、検出あり、検出なしの順。** `issues > 0`、`omitted > 0`、または検査済みの通常ファイルが 0 なら `incomplete` / 2。読めた文字が正規用途候補だけでも `findings` / 1。すべてのシグナルが 0 で読み切った場合だけ `clean` / 0。空の通常ファイルは検査できる。空のツリーは `no_files` を返す。シグナルはレビューの材料で、悪性判定や実行許可ではない。

## 文字の規則

Unicode 18.0.0 と IVD 2026-08-03 のデータを使用する。元のバイト順・スカラー順で各位置を 1 つの種別に分類する。正規化・字形への置き換え・コードの言語判定は行わない。出力に使うのは下表の固定名だけ。

| kind | 選択規則 | 典型的な level と注意 |
|---|---|---|
| `bidi` | Bidi_Control 全 12 符号位置 | `suspicious`。正規の右横書きの方向指定でも記録。アラビア文字やヘブライ文字自体は対象外 |
| `variation` | Variation_Selector 全 260 符号位置 | 登録済みペアや列の一部は `context`。単独は `review`。日本語の人名・地名の異体字にも必要 |
| `join_control` | Join_Control の 2 文字 | 登録済みの絵文字列内は `context`。ペルシャ語等の正書法も含め、ほかは `review` 以上 |
| `tag` | U+E0001、U+E0020..U+E007F | 登録された絵文字のタグ列は `context`。単独は `review` |
| `bom` | U+FEFF | 本文先頭は `context`、本文途中と名前は `review` 以上 |
| `default_ignorable` | 上記に分類済みのものを除く Default_Ignorable_Code_Point | `review` 以上。ゼロ幅空白、ソフトハイフン、結合制御用の一部の記号など |
| `private_use` | General_Category=Co、BMP と補助私用領域 A/B | `review` 以上。組織固有の外字やアイコンフォントでも生じる。表示はフォント依存 |
| `format` | 残る Cf | `review` 以上。既定で無視される属性に含まれない書式記号も記録 |
| `blank` | U+2800 | `review` 以上。空白の点字パターンも対象 |
| `noncharacter` | Noncharacter_Code_Point | `suspicious`。私用領域とは区別 |
| `separator` | Zl、Zp | `suspicious`。処理系によって行の扱いが違う |
| `control` | Cc。本文中の TAB・LF・CRLF の CR を除く。NUL は別途未完了 | `suspicious`。単独 CR、DEL、C1、名前の改行・タブも対象 |
| `space` | Zs から通常の ASCII 空白を除いたもの | 全角空白は `context`、ほかは `review`。字下げや改行禁止スペースも記録 |

`context` は規格にある使い方と一致する候補で、許可リストではない。結合濁点や単なる日本語、通常の絵文字単体には上記の属性がなければ反応しない。すべての結合文字を危険扱いする規則は置かない。

- 表示選択のペアは StandardizedVariants、emoji-variation-sequences と IVD のどれかに完全一致したもの。IVD の複数コレクションはペア単位で重複排除する。言語・書体・モンゴル文字の位置条件などの意味までは確認しない。
- 絵文字は Basic_Emoji の複数スカラー列、Emoji_Keycap_Sequence、RGI_Emoji_ZWJ_Sequence、RGI_Emoji_Tag_Sequence の最長一致を使う。正規の長い列の内部にある制御をまとめて危険視しない。未収録の表記や省略形が `review` になることがある。
- 既定で無視される文字・書式制御・私用文字・異体字セレクタ・結合制御・双方向制御・点字空白が隣接する場合は、登録済み絵文字の内部の隣接を除き、該当位置を `suspicious` に上げる。これはシンプルなレビュー優先度で、信頼度や悪性確率ではない。

## 不完全な入力

- UTF-8 だけを対象とし、先頭の UTF-16/32 系 BOM は `unsupported_encoding`。既知の ZIP、gzip、XZ、Zstandard、ELF、PDF、PNG、7z、tar の一部のシグネチャは `unsupported_format`。どちらも本文の検査完了に数えず、展開しない。ヘッダー判定だけなので、偶然一致した文章でも未完了になり得る。
- 不正な UTF-8 は `invalid_utf8` として不正バイト数を集計する。NUL は `nul_or_binary`。どちらの場合も他の読める位置の観測は残す。正しく符号化された U+FFFD は不正バイトと区別する。名前が不正 UTF-8 でも本文は別に検査し、全体は未完了とする。
- BOM なしの他形式や UTF-8 としても妥当なバイト列の元の文字コードは一意に判別できない。未知のバイナリやアーカイブを完全に判別する機能はない。文字コードが不明な資料は呼出元が未確認として別管理する。

## JSON の解釈

[機械可読スキーマ](../report/schema.json) の形に加え、[report.Check](../report/report.go) で固定順序、1 行、末尾 LF、重複・未知キー、数値の範囲、集計と終了値の対応を検証する。バイト列を受け取る段階で上限を守る。

| 項目 | 定義 |
|---|---|
| `schema`, `status` | `sukashi.v1` と上記 3 状態 |
| `entries`, `files` | 訪問した項目数と検査完了の通常ファイル数。列挙前や途中で失敗した未訪問数は推測しない |
| `context`, `review`, `suspicious` | 名前と本文の各分類の観測位置数。複数スカラーの絵文字 1 個で複数件になる場合がある |
| `issues`, `omitted` | 未完了の観測件数と、詳細を出力できなかったグループ数。どちらも未検査ファイル数とは異なる |
| `records` | `id + scope + kind + level` ごとの最初の位置と `count`。訪問順・初出順。位置の完全な列や検出値は保持しない |
| `id`, `scope` | 実行全体は 0 / `run`。ルートは 1。ほかは生バイト昇順の深さ優先・先行順で採番。`entry` は項目エラー、`name` はその basename、`content` は本文 |
| `offset`, `line`, `column` | 0 始まりのバイト位置、1 始まりの LF 区切りの行と Unicode スカラー列。タブも不正バイトも各 1 列。表示幅や UTF-16 位置とは異なる。`entry` / `run` はすべて 0 |

未完了の固定語彙には、前述の形式・上限のほか `usage`、`unsupported_platform`、`unsupported_kernel`、`descriptor_error`、`unsupported_filesystem`、`unavailable`、`link`、`hardlink`、`special`、`mount`、`changed`、`metadata_error`、`directory_error`、`read_error`、`close_error`、`internal` がある。OS 依存の詳細は外へ出さない。

## MCP 集計契約

`sukashi mcp -- /absolute/root` は検査を 1 回だけ行う。正常に初期化した接続または対応版のメタデータを持つ要求に対し、`sukashi_scan` が [7 項目のスキーマ](../internal/mcp/tool.json) で答える。固定値 `sukashi.summary.v1`、状態、context・review・suspicious・issues・omitted の非負整数を返す。階層、ID、位置、種別、明細は公開しない。未完了が優先する規則は同じ。RPC の終了と検査状態の区別、フレーム制限、許可した引数は [stdio 仕様](INTEGRATION.md) を参照する。
