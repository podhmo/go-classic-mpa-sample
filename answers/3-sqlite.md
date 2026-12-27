# 課題3: `modernc.org/sqlite` v1.62.0

根拠にしたソースは `go.mod` の `modernc.org/sqlite v1.62.0` です。driver の実装では `database/sql/driver` の型名を使っています。

## 1. `database/sql/driver` interface の実装

- `*Driver`: `driver.Driver`。`Open` を実装する（`driver.go:56,297-305`）。
- `*connector`: `driver.Connector`。`Connect` と `Driver` を実装し、`NewConnector` が返す（`connector.go:78-115`）。
- `*conn`: `driver.Conn`、`driver.ConnBeginTx`、`driver.ConnPrepareContext`、`driver.Execer`、`driver.Queryer`、`driver.ExecerContext`、`driver.QueryerContext`、`driver.Pinger`、`driver.SessionResetter`、`driver.Validator`（型と基本 interface は `conn.go:23`; context / ping methods は `conn.go:1115-1129,1515-1564`; legacy `Begin` は `conn.go:1052-1065`）。
- `*stmt`: `driver.Stmt`、`driver.StmtExecContext`、`driver.StmtQueryContext`（`stmt.go:17,64,275,477-495`）。
- `*rows`: `driver.Rows` と、`driver.RowsColumnTypeDatabaseTypeName`、`driver.RowsColumnTypeLength`、`driver.RowsColumnTypeNullable`、`driver.RowsColumnTypePrecisionScale`、`driver.RowsColumnTypeScanType`（`rows.go:20,96,114-129,277-342`）。
- `*result`: `driver.Result`（`result.go:7,27-36`）。
- `*tx`: `driver.Tx`（`tx.go:15,38-71`）。

同じ package に `ExecQuerierContext` という driver 独自 interface もあり、`driver.ExecerContext` と `driver.QueryerContext` を合成する（`sqlite.go:714-717`）。

この driver の production 型は `driver.DriverContext`、`driver.NamedValueChecker`、`driver.ColumnConverter`、`driver.RowsNextResultSet` を実装していない。`Driver` は `OpenConnector` ではなく `Open` を持ち（`driver.go:297`）、connector は独立した `NewConnector` で作られる（`connector.go:78-115`）。`stmt` の public method 群に `ColumnConverter` はなく（`stmt.go:64,275,477-495`）、`rows` は基本 `Rows` と上記 5 個の ColumnType interface を提供する（`rows.go:114-129,277-342`）。`NamedValueChecker` / `RowsNextResultSet` に対応する method も定義されていない。型の実装確認には `minigo inspect impl` も実行し、上記各型の実装とこれら optional interface の 0 件を確認した。

## 2. context cancellation の呼び出し経路

### `ExecContext`

`(*conn).ExecContext` → `(*conn).exec` → `(*conn).prepare` / `newStmtContext` → `(*stmt).exec` → `(*conn).step` → `sqlite3.Xsqlite3_step`（`conn.go:1227-1240,1252-1282,1546-1554`; `stmt.go:95-105,147-169`; `conn.go:451-466`）。

`stmt.exec` は context がすでに終了していれば先に `ctx.Err()` を返す。キャンセル可能な context なら `interruptOnDone` が progress handler と watcher goroutine を登録する。キャンセルを受けた watcher は `c.canceled` を立てて `c.interrupt` を呼び、別の libc TLS から `sqlite3.Xsqlite3_interrupt` を実行する（`sqlite.go:80-140`; `conn.go:877-894`）。SQLite の処理は次の VM step / progress callback で中断され、`conn.step` は SQLite のエラーコードを返す。`stmt.exec` の defer は watcher / busy handler が cancellation を見た場合、返却値を `ctx.Err()` にする（`conn.go:451-466`; `stmt.go:109-124`）。ロック待ちは `busyHandler` が context 完了で待機を打ち切る経路もある（`busy.go:48-89`）。

### `QueryContext`

`(*conn).QueryContext` → `(*conn).query` → `newStmtContext` → `(*stmt).query` → `(*conn).step` で最初の行まで進む（`conn.go:1329-1342,1252-1282,1556-1564`; `stmt.go:288-299,327-361`; `conn.go:451-466`）。この初回実行中は `stmt.query` が `interruptOnDone` を設定するため、上の `canceled` → `c.interrupt` → `sqlite3_interrupt` 経路で中断する。初回ステップでエラーになった場合、`stmt.query` は rows を閉じ、キャンセルなら `ctx.Err()` を返す（`stmt.go:302-325`）。

最初の行を返して `QueryContext` が戻った後は、各 `Rows.Next` が `rows.step` → `withWaitCtx` → `conn.step` を通る（`rows.go:129-139,263-275`; `conn.go:1291-1309`）。この経路のコメントには「lock wait のみが context を監視し、f 自体は interrupt されない」とある。従って、最初の行を返した後に SQLite が長い VM 実行中で context がキャンセルされても、その実行自体に `sqlite3_interrupt` は登録されていない。lock wait はキャンセルで止まり、step がエラーを返した場合は `ctx.Err()` に置き換わるが、通常の VM 実行がすぐ止まる保証はない（`conn.go:1285-1309`）。

## 3. DSN query parameter と処理関数

Driver が解釈する parameter は `driver.go:90-110,131-136,155-202,204-240,254-284` に記載され、query は `url.ParseQuery` で読む（`sqlite.go:149-163,179-190,215-245,261-290,316-320`）。

| DSN parameter | 処理する関数 | 内容 |
| --- | --- | --- |
| `_pragma` | `applyQueryParams` (`sqlite.go:316-343,473-497`) | `PRAGMA` に続けて各値を SQL として実行。複数指定可。 |
| `_busy_timeout`, `_timeout` | `dsnPick`, `applyQueryParams` (`sqlite.go:283-290,348-353,458-462`) | `PRAGMA busy_timeout`。 |
| `_auto_vacuum`, `_vacuum` | `dsnPick`, `applyQueryParams` (`sqlite.go:355-360,464-470`) | `PRAGMA auto_vacuum`。 |
| `_foreign_keys`, `_fk` | `dsnPick`, `applyQueryParams` (`sqlite.go:362-367,499-503`) | `PRAGMA foreign_keys`。 |
| `_journal_mode`, `_journal` | `dsnPick`, `applyQueryParams` (`sqlite.go:369-383,505-509`) | `PRAGMA journal_mode`。 |
| `_synchronous`, `_sync` | `dsnPick`, `applyQueryParams` (`sqlite.go:385-390,511-515`) | `PRAGMA synchronous`。 |
| `_query_only` | `applyQueryParams` (`sqlite.go:392-397,517-523`) | `PRAGMA query_only`。 |
| `_time_format` | `applyQueryParams` (`sqlite.go:399-405`) | 時刻を書き込む文字列形式。 |
| `_time_integer_format` | `applyQueryParams` (`sqlite.go:406-416`) | 時刻を Unix 秒 / milli / micro / nano の整数で書く形式。 |
| `_timezone` | `applyQueryParams` (`sqlite.go:418-424`) | `time.LoadLocation` で読み書きの timezone を解決。 |
| `_txlock` | `applyQueryParams` (`sqlite.go:426-432`) | transaction の deferred / immediate / exclusive mode。 |
| `_inttotime` | `applyQueryParams` (`sqlite.go:434-441`) | integer time 値の読み取り変換を有効化。 |
| `_texttotime` | `applyQueryParams` (`sqlite.go:443-450`) | DATE / DATETIME 等の TEXT 値の time 変換を有効化。 |
| `_dqs` | `applyDQSConfig` (`sqlite.go:166-205`) | SQLite の double-quoted string literal 互換動作を切り替える。 |
| `_defensive` | `getDefensiveMode`, `applyDefensiveConfig` (`sqlite.go:207-245`) | defensive mode を検証・設定。`newConn` で open 前に検証し、open 後に適用（`conn.go:99-103,149-155`）。 |
| `_error_rc` | `getErrorRcMode` (`sqlite.go:247-275`) | synthesized SQLite error の文字列生成 mode。`newConn` で読み取る（`conn.go:99-101`）。 |
| `vfs` | `getVFSName` (`sqlite.go:149-164`) | VFS 名。`newConn` で取得し open に渡す（`conn.go:73-89`）。 |
| `mode`, `cache`, `immutable`, `nolock`, `psow`, `modeof` | SQLite 自身（driver は解釈せず `sqlite3_open_v2` に渡す） | `file:` URI の場合だけ SQLite が処理する。plain filename では driver が query を除いてから open するため反映されない（`driver.go:99-108,279-285`; `conn.go:79-90`）。 |

`vfs` は underscore なしだが driver が読み取る。plain filename の query は処理後にファイル名から外し、driver が知らない query key は無視される。`file:` URI では SQLite URI parameter がそのまま SQLite に渡る（`driver.go:90-108`; `conn.go:79-90`）。
