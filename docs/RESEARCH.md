# 先行調査と設計判断

2026-12-30 UTC に参照した公表資料。既存製品の記述は各プロジェクトが公開する説明の比較で、実行比較や個別製品の脆弱性評価は行っていない。

## 何を入口で検査できるか

MITRE は不可視 Unicode の悪用を T1027.018 に分類し、GlassWorm を S9010 として記載している。対象には私用領域など、一般の不可視制御だけではカバーできない信号もある。ここで観測するのは文字とファイルの状態だけ。特定のソフトウェアへの帰属、通信、実行後の振る舞いを推定しない。[MITRE T1027.018](https://attack.mitre.org/techniques/T1027/018/) と [MITRE S9010](https://attack.mitre.org/software/S9010/)

| 資料 | この試作への反映 |
|---|---|
| [UTS #55 Unicode Source Code Handling](https://www.unicode.org/reports/tr55/tr55-5.html) | 空白・既定で無視される文字・双方向の表示には正規用途がある。表示と論理順の違いを意識し、行とバイト位置を残す。エディタの表示仕様の実装は範囲外 |
| [UTS #39 Unicode Security Mechanisms](https://www.unicode.org/reports/tr39/tr39-34.html) | 混在スクリプトや紛らわしい識別子の検出は別の問題として切り離す。日本語・複数の文字体系の同時使用を一律に危険扱いしない |
| [UAX #31 Unicode Identifiers and Syntax](https://www.unicode.org/reports/tr31/tr31-45.html) | 識別子ごとに採用し得るプロファイルが異なる。全ファイルを同じ識別子文法で解釈せず、属性と文脈を併記する |
| [UAX #44 Unicode Character Database](https://www.unicode.org/reports/tr44/) | 属性データを版とハッシュで固定。一般カテゴリと派生属性の両方を使用 |
| [UTS #51 Unicode Emoji](https://www.unicode.org/reports/tr51/) | 絵文字の結合や表示選択は公式の列との一致を確認。存在だけで非表示にしない |
| [UTS #37](https://www.unicode.org/reports/tr37/) と [IVD 登録簿](https://www.unicode.org/ivd/) | 日本語を含む漢字の字形指定には、基底文字とセレクタの登録ペアを使う。単に漢字の後ろという理由だけでは承認しない |

この CLI は上記規格の完全な適合実装を名乗らない。コードの字句構造や視覚的な同一性に踏み込まず、静的なレビューの優先付けに必要な範囲を採用した。

## どこが既存と重なるか

| 製品・用途 | 公表されている機能と重複 | 今回の判断 |
|---|---|---|
| [anti-trojan-source](https://github.com/lirantal/anti-trojan-source) | 制御文字・書式記号等の検査、CLI、JSON、ESLint。README の JSON 例にはファイル名・コードポイント・周辺断片がある | 人が原文を参照する用途に便利な情報でも、モデルに自動転送する経路では除外する。単なる JSON 化では要件を満たさない |
| [ghostchar](https://github.com/sgaunet/ghostchar) | 不可視文字・PUA・双方向制御、機械可読出力、サイズ制限が重なる。README は無効 UTF-8 やバイナリのスキップを説明 | 今回は未検査を全体の終了 2 に反映し、位置を匿名 ID に結び付ける |
| [ghostscan](https://github.com/jcouture/ghostscan) | 単一 JSON、検出・スキップ・エラーの区別、除外指定がある | エラーと検出の区別にも先行例がある。今回は名前・自由文のない厳格な出力、外部設定なし、復元処理なしを組み合わせる |
| [invisible-unicode-scan](https://github.com/ShaneBreazeale/invisible-unicode-scan) | GitHub Actions で不可視文字をチェックする仕組み | この試作は任意の CI から固定バイナリで呼び出す。対象管理の workflow を信頼しない |
| [Aikido Safe Chain](https://github.com/AikidoSec/safe-chain) | パッケージマネージャー利用時の保護 | 取得経路と、既に手元にあるソーステキストの静的確認を別々に運用する |
| [Gitleaks](https://github.com/gitleaks/gitleaks) と [Lefthook](https://lefthook.dev/) | 秘密検出とフック管理の周辺機能 | PII や秘密の検出をこの試作に含めない。ハーネスの検査から得た生の名前・ログを別ツールで再露出させない |

**採用理由は、出力も保護対象とした通しの境界にある。** 固定の語彙、匿名 ID、グループごとの最初の数値位置、件数、出力の上限を組み合わせる。受信側にも検証器を用意し、機密性の高い環境では位置情報をさらに落とす。値・文字列・ファイル名を便利な形式にエスケープしただけの詳細表示は提供しない。先行製品に同様の全機能が存在しないという主張ではない。

## sukashi の公開名の確認

以下は旧版開発時（2026-12-31 UTC）の匿名照会結果。観測時点以降の登録状況や権利を保証しない。

| 照会先 | 観測 |
|---|---|
| [GitHub 公開リポジトリ検索](https://api.github.com/search/repositories?q=sukashi+in:name+is:public&per_page=100) | HTTP 200。30 件中、大文字小文字を区別せずリポジトリ名が完全一致したものが 9 件。検索応答の incomplete_results は false |
| [npm](https://registry.npmjs.org/sukashi) | HTTP 200。登録名の完全一致を確認。[既存パッケージの定義](https://github.com/syumai/sukashi/blob/main/package.json) と [プロジェクト説明](https://github.com/syumai/sukashi) は別用途の HDR 画像表示ライブラリ |
| [PyPI](https://pypi.org/pypi/sukashi/json) | HTTP 404 |
| [RubyGems](https://rubygems.org/api/v1/gems/sukashi.json) | HTTP 404 |

sukashi（透かし）は本プロジェクトの名称として使う。名前の空き、将来の登録可否、商標・権利、他サービスの状況は判断できない。同名成果物に取り違えないよう、検証済みのローカルファイルを絶対パスで参照する。名前だけを指定した自動ダウンロードや latest 解決は行わない。パッケージ名の予約や登録は行っていない。

レジストリ経由の配布は行っていない。[配布名と実行名の分離](DISTRIBUTION.md) は固定したローカル wheel とスコープ付きのローカル npm パッケージで検証した。npm の裸名は他製品。スコープ、PyPI、RubyGems、MCP Registry の公開名・識別子は未確定。
