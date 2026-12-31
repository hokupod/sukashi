# 依存導入前の GitHub Action

[ルートの定義](../action.yml) は Linux 用の composite action です。信頼済みのジョブから、用意済みの読み取り専用スナップショット 1 点を指定します。導入、チェックアウト、ロックの生成や依存解決は行いません。チェックを通っても、配布者や依存グラフ全体を承認したことにはなりません。

## ジョブ例

以下はワークフローの一部です。固定した使い捨てランナーの例であり、リポジトリにワークフローは導入していません。事前に管理者が Go 1.27.5、Linux x86-64 とスナップショットを用意していることが前提です。管理した入力だけを読み取り専用で渡し、秘密情報、書き込み権限、他のジョブとの共有キャッシュは与えません。対象のビルド、シェル初期化、Python 環境やフックに先立って実行します。

```yaml
permissions: {}
jobs:
  inspect:
    runs-on: [self-hosted, linux, x64, ephemeral-scan]
    timeout-minutes: 5
    steps:
      - uses: hokupod/sukashi@b475089ea153eb4ac2826b2d01413d5152e46bfc
        with:
          go: /opt/go1.27.5/bin/go
          mode: npm
          target: /input/notes.tgz
          lock: /input/package-lock.json
          sha256: 79a704efc100985972d68e17dc7e68178be56b377174f7c866eb672f6cb39391
```

`ephemeral-scan` は環境側で決めるラベルの例です。公開リポジトリの任意の PR に対して常設の self-hosted runner を使わないでください。信頼境界を維持できない場合はジョブを起動しません。パスは固定の管理用の値にして、PR のタイトル、本文、パッケージ名、モデルの回答などを式に展開しません。ランナーが準備・入力の表示や外部 Action の取得を行うことがあるため、ログはモデルに渡しません。スキャン時の通信制限は OS 側でも行います。

例の [コミット](https://github.com/hokupod/sukashi/commit/b475089ea153eb4ac2826b2d01413d5152e46bfc) と SHA-256 は組で扱います。コードをレビューし、ピンとハッシュを別の信頼済み手段で承認してください。可変のブランチやタグは使用できません。追加 Action の参照はありません。導入前に禁止された操作を含む別のステップが動かないよう、ジョブの全体を確認します。

## 判定手順

1. [実行部](../action/scan.sh) は `github.action_repository` と `github.action_ref` の形式を確認し、入力を環境変数から引用付き引数で渡します。実際にそのコミットを取得するランナーと、保護されたワークフローを信頼します。自己申告だけでコミットの真正性を証明できません。
2. 環境の継承を制限し、ネットワーク取得を無効にしたローカル Go で [結果検査器](../dev/actioncheck/main.go) を作ります。`binary` の指定がなければ固定ソースと Unicode データから作業用コピーで生成表を作り、ハッシュを確認してビルドします。指定時は事前に来歴と署名を承認した通常ファイルを専用領域へコピーします。いずれも実行前に `sha256` と照合します。自動ダウンロードや任意のビルド引数はありません。
3. `source` は通常のファイル検査、`inspect` は配布物のみ、`npm` と `uv` は対応するロックと配布物の照合です。最後の 2 つだけに `lock` が必要です。`inspect` でロック照合を代替できません。
4. 実行は 60 秒、停止猶予 5 秒です。出力ファイルを制限し、終了 0、空の標準エラー、改行込み 32 KiB 以下の契約どおりの出力、モード・件数の一致を求めます。異常や `findings`、`incomplete` は停止します。シェルは固定の 1 行だけを通知して一時領域を片付けます。ジョブの中断・時間切れ、結果の欠落も通過扱いにしません。

ローカルでは `action.yml` の実行ブロックからソースビルドと事前ビルドの両方を試しました。合成入力による通常、npm、uv、内容変更、正規用途候補、ハッシュ不一致、ロック不足、可変参照の 8 例です。GitHub 上のランナーによる実行、OS の分離やリリース検証は未確認です。

## 将来の発行工程

- 検査ジョブと発行ジョブを分離します。検査例では `permissions: {}` を使います。別途チェックアウトが必要なら、レビュー済みの Action を完全なコミット ID に固定し、必要な `contents: read` のみに絞ります。
- 承認された版に限り、固定ソース、ビルド環境、Go 標準ライブラリと Unicode データの版・ライセンス、OS/CPU、実行物と各包装のダイジェストを結ぶ SBOM とビルド来歴を用意します。署名、対象リポジトリ、ワークフロー、コミットとファイルのダイジェストを利用側でも検証します。
- 発行の別途承認後に、保護された環境で OIDC と短命の権限を検討します。GitHub の証明用には必要なジョブだけに `id-token: write` と `attestations: write` を与え、npm では所有者・配布名・ワークフローとの対応を固定した trusted publishing を検討します。長期トークンを検査対象に渡しません。現時点で発行・証明・Marketplace 登録はしていません。

[GitHub のセキュリティ指針](https://docs.github.com/en/actions/reference/security/secure-use)、
[メタデータ構文](https://docs.github.com/en/actions/reference/workflows-and-actions/metadata-syntax)、
[コンテキスト](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts)、
[artifact attestations](https://docs.github.com/en/actions/concepts/security/artifact-attestations)、
[npm trusted publishers](https://docs.npmjs.com/trusted-publishers/) を参照してください。
