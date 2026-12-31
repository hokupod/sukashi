# Go への統一と検査境界の経緯

## 何を維持し、何を置き換えたか

0.1 の仮称は veilscope。0.2.0 でコマンド、モジュール、JSON スキーマ、MCP ツール名を sukashi に揃えた。固定ルートを読む処理と単発レポートを核に、同じ Go 実行物に起動時の集計だけを渡す stdio の処理を追加した。MCP 呼び出しでパスを選ぶことはできない。

公開用モジュール名は `github.com/hokupod/sukashi`。公開用に組み直した履歴は旧試作の実装単位を選んで整理したもの。起点には Go のコード、単体テスト、固定データ、必要なライセンスを収めた。時刻は再構成した時点である。以前の比較実装を現在のビルド履歴へ混ぜていない。

- 旧版では独立照合を Ruby、起動試験と配布の一部を Python で書いていた。現在は [検査対象の観測](../dev/observe/main.go)、[期待値の計算](../dev/reference/)、[出力契約](../dev/contract/)、[実際の利用経路](../dev/entry/)、[wheel の作成](../packaging/) をすべて Go で行う。
- 言語を統一しても、期待値を製品で計算してしまうと検査の意味を失う。比較側には製品を import させず、別プロセスの入出力だけを照合する。コンパイラや標準ライブラリの共通原因による誤りは残る。
- 旧参照器の最初の原案は単独の NUL を一般の制御文字に分類した。本文では検査未完了とする仕様であり、本体はそのとおりに動いていた。旧参照側を訂正した。新しい検証器にも NUL の単独例と固定結果を残した。
- Go への移行時は旧署名済み 0.2.0 との互換性を実際のバイナリで再測定した。旧試験の件数を新試験の実績に加算していない。乱数のアルゴリズムが異なるため、固定シードの合成入力も旧版と同じ並びとはみなさない。

## 以前に行った Ruby と Spinel の比較

以下は過去の小規模な実現性試験であり、現在のビルド要件には含めない。

Linux x86-64、GCC 14.2.0。Go 1.27.5、CRuby 4.0.10、Spinel 2026.12.22.1（955e161b4b）で比較。Ruby 本体と Spinel コンパイラはハッシュ照合した公式ソースアーカイブから隔離先でビルドした。システムへのインストール、対象の Gemfile の読み込み、gem の追加は行っていない。Spinel の配布アーカイブ内の Prism / RBS ソースを使った。このビルドでは生成ヘッダー作成に Ruby が必要だった。

当時の比較用プローブは信頼済みの新しい合成フィクスチャ内の固定名 1 個だけを読み、通常ファイル・リンク数・上限 256 bytes を確認する。Go 本体と同じ属性表 70 区間をビルド時に Ruby へ数値定数として組み込み、Ruby 原稿を CRuby と Spinel の両方で使った。`File.lstat`、`File.binread`、`valid_encoding?`、`each_codepoint`、通常の配列とブロックを使用。ASCII の小さな JSON で状態・件数・属性の論理和を比較した。各出力は 64 bytes 以下、想定した終了値、stderr なしを条件とした。

| 観測 | Go | CRuby | Spinel |
|---|---|---|---|
| 初回の 26 ケース | 26 一致 | 25 一致。空ファイルだけ例外 | 26 一致 |
| 修正後の同じ 26 ケース | 26 一致 | 26 一致 | 26 一致。通常リンクと静的リンクの両方を確認 |
| ELF の依存 | CGO 無効で動的セクションなし | Ruby ランタイムとその共有ライブラリが必要 | 通常リンクは libc / libm。追加で静的リンクも確認 |
| 完全な CLI 境界の検証 | 本体で実装して確認 | 未実装 | 未実装 |

- 空ファイルで長さ指定の `File.binread` に直ちに `force_encoding` を呼ぶ初版は、CRuby で nil になり例外、Spinel の実行結果は空として成功した。Ruby 側に空バイト列の既定値を設け、両言語で読取量とサイズの一致を検査して再試験した。特定の呼出し方と版での観測であり、コンパイラ全体に一般化しない。
- 正常な日本語、結合濁点、異体字・絵文字、単体の双方向制御・私用文字、改行、NUL、不正 UTF-8、UTF-16、サイズ境界、通常のリンク・ディレクトリ・欠落を含む。プローブの分類は属性の存在確認まで。IVD や絵文字の完全一致、CLI の出力契約、競合時の安全性まで 3 系統が同等という意味はない。
- Go・Ruby のプローブにある `lstat` の後で名前をもう一度開く方式は、信頼したテスト場所での実現性確認に限る。製品の検査経路として使わない。Go コアだけが `openat2`、FD 固定、マウント境界、再検査、全体予算、匿名 ID と出力検証を備える。
- Spinel の `-c` で生成した C では、読み取り・符号化判定にランタイム関数を使用し、当時の `each_codepoint` は `sp_str_codepoints_walk` に変換された。固定版の実装では非 ASCII の UTF-8 でコードポイント配列を作る。小さな入力なら問題を観測していない。大きいファイルを同じ書き方で扱う場合、追加メモリと上限を別途実測する必要がある。
- `--link -static` 版は動的セクションがなく 26 ケースを通過。リンカーは glibc の名前解決関連関数について警告し、未使用部分の除去は考慮していないとも表示した。これだけで実行時の通信や依存が存在すると断定できない。全機能・全 OS の静的配布を保証する証拠にもならない。

[固定版の Spinel README](https://github.com/matz/spinel/blob/2026.12.22.1/README.md) と [制約](https://github.com/matz/spinel/blob/2026.12.22.1/docs/limitations.md) は C への AOT 変換、Ruby 間の挙動差、文字列の UTF-8 / ASCII-8BIT 中心の扱いを説明する。当時の UTF-8 限定方針なら文字コードの制限だけで不採用にする理由は弱い。将来の再評価には、記述が Ruby として自然なまま、同一 FD に対する安全な読み取り、全体上限、エラー非反映、生成 C とメモリ挙動を検証できることを条件とする。

## Ruby SDK と MCP

**0.2.0 は Go の同じ実行物で、引数を持たない集計ツールを 1 個だけ提供する。** 2025-11-25 の初期化と 2026-07-28 の要求別メタデータを使う限定的な stdio 実装である。直接実行とローカル wheel で同じ動作を確認でき、起動時に認可された入力と MCP の受信処理を切り離せる。モデルに登録情報や依存解決を委ねない。

| 比較点 | 採用した Go 実装 | 公式 Ruby SDK を別アダプタにする案 |
|---|---|---|
| 版と保守 | 2 版の必要な操作だけ。数値 ID の制限や独自の拒否方針がある。仕様差の追従は自前 | [v1.14.0 の対応表](https://github.com/modelcontextprotocol/ruby-sdk/blob/v1.14.0/docs/protocol-versions.md) は 2026-07-28 と 2025-11-25、2025-06-18、2025-03-26、2024-11-05 を掲載。版交渉や広いクライアント互換性を保守する利点が大きい |
| 依存 | 通常のビルドは外部 Go モジュール 0。実行時の Ruby・Python・SDK は不要 | [mcp 1.14.0](https://github.com/modelcontextprotocol/ruby-sdk/blob/v1.14.0/mcp.gemspec) は Ruby 2.7 以上、json_schemer 2.4 以上を宣言。これは下限。運用には保守対象の Ruby、本体、全推移依存を OS 別に固定し照合する必要がある |
| 受信と出力 | 入力 8 KiB、応答 2 KiB、64 フレーム。重複キーと文字列 ID を拒否。未知の要求をエラー文に挿入しない | [SDK の stdio](https://github.com/modelcontextprotocol/ruby-sdk/blob/v1.14.0/lib/mcp/server/transports/stdio_transport.rb) には既定 4 MiB のフレーム制限と例外通知がある。制限値、ログ・通知、エラー内容、ID とスキーマの扱いを受信前後で検証する必要がある |
| 配布と権限 | 同じ静的 Go ファイルを直接または検証済みローカル wheel で使える | Ruby・SDK と Go 本体の双方が必要。分離する場合は起動側が一度だけスキャンし、検証済み集計だけを SDK に渡す。SDK 自体にパス、実行権限、対象の設定、対象の Gemfile を与えない |
| 再評価条件 | 固定操作で足りる範囲に維持。適合性の主張は限定 | 複数クライアント、広いメタデータ、版更新の追従が必要になれば優先して検討。Ruby SDK との実接続、Spinel での SDK コンパイル、全 gem の解決と互換性は未確認 |

[公式 SDK 一覧](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/docs/docs/2026-07-28/sdk.mdx) の Ruby は Tier 1。[Ruby SDK の版説明](https://ruby.sdk.modelcontextprotocol.io/protocol-versions/) も参照した。公式の位置付けだけでアダプタの権限や出力の安全性が決まるわけではない。[json_schemer の gemspec](https://github.com/davishmcclurg/json_schemer/blob/master/json_schemer.gemspec) には bigdecimal、hana、regexp_parser、simpleidn の依存がある。採用時には正確な推移版、出所、ハッシュ、ライセンス、ネイティブ拡張と配布条件を個別に記録し、検証済みのローカル資材に限定する。

SDK の gemspec は Apache-2.0 を表記する。[固定版の README](https://github.com/modelcontextprotocol/ruby-sdk/blob/v1.14.0/README.md) は新規寄与の Apache-2.0 と既存部分の MIT に言及している。json_schemer と [Spinel](https://github.com/matz/spinel/blob/2026.12.22.1/LICENSE) は MIT。Ruby 自体は [Ruby License / 2-clause BSD](https://www.ruby-lang.org/en/about/license.txt) の選択肢を持つ。これらのコンパイラ、ランタイム、SDK、生成 C、比較用バイナリを配布物には含めていない。RubyGems の MCP Registry 対応は [提案 #1582](https://github.com/modelcontextprotocol/registry/issues/1582) があり、運用経路としては未確認。
