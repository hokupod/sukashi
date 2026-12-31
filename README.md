# veilscope 0.1.0

この履歴は初期の実装を機能単位で整理したもの。コミット時刻は整理時点を表す。

入力を実行しない静的検査。Linux の信頼できるローカル環境で通常ファイルを読み、検出内容を数値と固定名で報告する。対象は信頼側が定めた絶対パスを使う。検出は悪性を確定しない。未完了を通過扱いにしない。

信頼済みのソース直下で [固定表を生成](ucd/README.md) してから `GOTOOLCHAIN=local GOWORK=off GOENV=off GOPROXY=off GOSUMDB=off CGO_ENABLED=0 go test -buildvcs=false -count=1 ./...` を実行する。
