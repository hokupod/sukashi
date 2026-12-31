# AI と人の分担

**未検査を通過扱いしない。** 文字の観測だけで悪性や安全は確定できない。検査前に AI が対象の名前や指示書を読むと、出力を制限しても別経路が残る。検査と開発を別の作業場所に分ける。

## 推奨する構成

1. 管理側で承認済みの読み取り専用スナップショットを用意する。ソースの範囲とスナップショットを識別する信頼側の番号を、AI に渡さない管理記録に保管する。対象のファイル名・パス・ブランチ名をログの見出しに使わない。
2. 署名・ハッシュを照合した信頼済みのツールを対象外の変更不可の場所に配置する。起動時のルートは管理者が固定する。シェルを介さず、例えば次の引数配列を使う。文字列の分割、補間、ワイルドカード、モデルからのパス指定は不要。
3. 呼出元は使い捨ての専用ユーザー、ネットワークなし、秘密なし、書き込み不可の入力、無関係なマウント・FD なし、対象外の空の cwd と環境変数の許可リストで起動する。単発の CLI では標準入力を閉じる。MCP は専用パイプだけを渡す。古い PATH、デバッグ・トレース・言語ランタイムの環境設定は引き継がない。
4. 単発の CLI は独立した上限で stdout と stderr を同時に処理する。stdout は 32,769 バイト目で停止し、stderr は 1 バイトでも未完了にする。どちらの生データも失敗時に表示しない。例えばローカルの小規模ジョブでは実時間 30 秒、メモリ cgroup 128 MiB、FD 128 を出発点として実環境で調整する。上限超過なら子を停止して回収し、未完了扱いにする。これらの OS 制限はホスト側の設定例。
5. 終了値と完全な 1 文書を [report.Check](../report/report.go) で同時に検証する。ホストが必要な場合だけ匿名 ID・位置を安全な管理画面に残す。モデル側には [bridge.Reduce](../bridge/bridge.go) の集計だけを渡せる。自由なログ文字列、ファイル名、コード断片、コードポイント、例外文、標準エラーは渡さない。

```json
["/opt/verified/sukashi","--","/input/frozen-source"]
```

信頼済みホスト内で使う Go の例。引数は上記の境界を実施した後のキャプチャ結果。呼出元がタイムアウトや欠落を検知したら `completed` を false にする。

```go
summary := bridge.Reduce(stdout, exitCode, completed, hasStderr)
switch summary.Status {
case "clean":
    // この静的検査だけが完了。別の必須審査は継続する。
case "findings":
    // 人の確認待ち。モデルには summary だけを返す。
default:
    // 未完了。停止し、担当者が理由を確認する。
}
```

この変換で返るデータの例。実際に使う JSON は余分なフィールドや装飾を含めない。

```json
{"schema":"sukashi.summary.v1","status":"findings","context":1,"review":0,"suspicious":0,"issues":0,"omitted":0}
```

## ハーネス別の使用例

| 環境 | 管理側で固定する使い方 |
|---|---|
| Codex | 検査段階では対象を通常の開発ワークスペースとして読み込まず、空の信頼済み作業場所から上記の専用操作だけを許可する。承認・サンドボックスの設定を先に確認する。[Codex の権限設定](https://learn.chatgpt.com/docs/agent-approvals-security) |
| OMP（Oh My Pi） | 管理した起動設定で固定操作に結び付け、対象由来の拡張やツール定義を読み込まない。自動読込を止められない構成なら検査をホスト側で済ませ、集計を後から渡す。[OMP の公式リポジトリ](https://github.com/can1357/oh-my-pi) |
| CI | 保護されたジョブ定義で検証済みの実行物を固定し、信頼できる入力準備段階で作ったソースだけを読む。対象のビルド・テスト・依存導入前に、上の 3 分岐を適用する。失敗を一律成功に変える設定や生ログ出力を避ける |
| Safe Chain / Gitleaks | パッケージ取得時の確認、秘密情報検出、Unicode 検査を独立した必須チェックとして扱う。Gitleaks の結果に含まれ得る秘密・断片・パスは同じ AI 入力へ連結しない |
| Lefthook / Git staged | 現段階では導入しない。作業ツリーの結果から index の内容を推定しない。管理側の隔離ジョブを優先する |

これらは接続方針であり、各サービスでの設定変更や実環境での動作確認は行っていない。シェル全体や無制限のファイル閲覧権限しか渡せない環境では、上記の専用操作に権限を限定できない。別の信頼済みジョブに切り離す。

## 人による場所の確認

1. 管理側に残した同じ凍結済みルート、同じバイナリ、同じ権限を使う。機械レポートの `id` と `scope` を確認する。別スナップショット間の ID は比較できない。
2. 人だけの端末で `/opt/verified/sukashi --human -- /input/frozen-source` として再検査する。ID、分類、件数、位置が一致することを確認する。出力の数値 `device` と `inode` はローカル限定。0 の場合は未取得の可能性がある。
3. 例として `route=0.2.1` はルートから、生の名前バイトの昇順で第 2 項目、その中の第 1 項目。隠し項目も含め、ディレクトリを先に並べない。ロケール順や自然順ではない。対応する信頼済みのローカル閲覧環境で同一のデバイス・inode を照合する。番号の対応が取れなければ作業を止める。
4. 本文位置は 0 始まりのバイト位置を優先する。文字表示が必要なレビューは、データだけを扱える隔離環境で、方向制御・端末制御を解釈せず、プラグイン・自動プレビュー・タスク・外部参照を止めた上で人が行う。名前や内容をコマンド、チャット、端末の生表示へ貼り付けない。ツールには原文を返す機能はない。

数値の位置と件数だけでも情報は残る。厳格な環境ではモデルへは 3 状態だけを伝え、人の端末に詳細を閉じ込める。モデルに「念のため元ファイルを開く」等の追加操作を許さない。

## ローカル MCP の使い方

信頼した親が、シェルを通さず次の引数で起動する。標準入力と標準出力は親子間だけのパイプにする。ルートは AI が操作できない起動設定で固定する。パス例は管理者が用意する場所を示す。

```json
["/opt/verified/sukashi","mcp","--","/input/frozen-source"]
```

起動時に 1 回だけ読み取り、検証済み集計を保持する。ツール呼出しでファイルを再度開く処理はない。別のスナップショットは新しいプロセスで扱う。スキャン中に変更があった場合に一貫した時点を保証する機能はない。起動前に入力を凍結する。親の起動待ち時間には検査時間も含まれる。

[固定ツール定義](../internal/mcp/tool.json) は `sukashi_scan` だけ。空の `arguments` は省略可。パス、URI、フィルター、ファイル選択、表示設定を受け取らない。標準出力は JSON-RPC 専用。プロンプト、リソース、サンプリング、モデル起点の roots、ネットワーク、動的登録、自動修正は実装しない。stdout の JSON を生成する [stdio 層](../internal/mcp/) にはファイルを再検査する関数を渡さない。

### 2025-11-25 の初期化

次はクライアントが送る 4 行。実際には最初の応答で対応版、ツール機能、サーバー情報を確認してから初期化通知を送る。通知に応答はない。続いてツール一覧の完全一致を確認してから呼び出す。

```jsonl
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"local-review","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sukashi_scan","arguments":{}}}
```

### 2026-07-28 の要求

この形式には初期化の状態がない。対応版を調べる `server/discover` は任意。各要求で `_meta` の版とクライアント機能を指定する。任意の `io.modelcontextprotocol/clientInfo` には `name`、`version`、省略可能な `title` だけを受け付ける。クライアントの自己申告を権限の根拠に使わない。

```jsonl
{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}},"name":"sukashi_scan","arguments":{}}}
```

### 受信側の契約

- 管理側で割り当てた重複のない十進整数 ID（0 から 9,007,199,254,740,991）を使う。文字列 ID、負数、小数、指数表記は拒否する。後続のモデルに ID、通信フレーム全体、ツールエラーや生ログを渡さない。
- 1 行 1 JSON、UTF-8、末尾 LF を含め入力 8,192 bytes、応答 2,048 bytes、1 プロセスは通知も含め 64 行まで。コンテナの入れ子は 16 段まで。バッチ非対応。同じキーの重複、未知の引数、余分なメソッド、版違いは固定エラーにする。不正な ID には null を使う。不明な版のエラーに要求元の文字列を入れない。標準の任意機能や全クライアントとの相互運用を保証しない。
- 親は UTF-8・サイズ・キー重複・正しい ID とスキーマを検証する。`structuredContent` は固定 7 項目だけ。互換用 `content` は同じ集計の JSON を 1 個だけ持つ。両者の一致を確認し、モデルには検証した集計だけを渡す。2026 形式の完了応答には `resultType` が付く。明細や表示が必要なときは人が先述の CLI を使う。
- 検査未完了は `isError=true` と `status=incomplete`。個別の RPC エラー、タイムアウト、stderr、欠損、不一致、制限超過、プロセス異常終了は受信側で未完了にする。MCP モードの終了 0 は通常の EOF、2 は引数形式・入出力・フレーム上限等の失敗を表す。終了 0 だけで検査を通過させない。
- 独立した親が起動、各応答、セッション全体の期限を設ける。応答が途切れたら終了させ、再利用しない。受信側が使い終わったら stdin を閉じて終了を確認する。認可、メモリや時間、ログ保護は親の責任。stdio を使っても任意のクライアントを信頼できることにはならない。

[従来の初期化](https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle)・[stdio](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)・[版の扱い](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning)・[要求メタデータ](https://modelcontextprotocol.io/specification/2026-07-28/basic/index)・[検出](https://modelcontextprotocol.io/specification/2026-07-28/server/discover)・[ツール](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)・[実際のパイプ試験](../dev/entry/mcp.go)

Git index の取得経路は別途設計が必要。オブジェクトの型・サイズ・欠落、サブモジュール、外部フィルター、フックの信頼境界を評価する。コアは Git を起動しない。

## 配布物の単発検査

モデル起点で URL・パス・ロック・バージョンを選択させない。管理側が準備した配布物にだけ [専用 CLI](PACKAGES.md) を使う。ホストはタイムアウト・受信上限・標準エラー・終了値を確認し、最大 32 KiB の標準出力全体を [`packagewire.Check`](../packagewire/result.go) に渡す。期待したモード、列挙数、各 ID、必要なロック照合を確認する。構造検査用の相対 Schema 参照は手元の固定ファイルで解決する。モデルには検証済みの状態と必要最小限の数値だけを返し、準備やランチャーの診断、照合用の配布ファイル名・ハッシュを含めない。異常や不一致は必ず停止する。

MCP の `sukashi_scan` に配布物の選択や取得の権限は追加していない。CI から検査する際は [固定した Action の例](ACTION.md) に従い、パッケージを導入するジョブと別に扱う。
