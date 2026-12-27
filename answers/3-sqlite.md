# 課題3: `modernc.org/sqlite` 調査

対象バージョン: `modernc.org/sqlite@v1.62.0`（`go.mod:8`）
ベースパス: `/go/pkg/mod/modernc.org/sqlite@v1.62.0`
標準ライブラリ参照先: `database/sql/driver`（Go 1.27.3、`/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.3.linux-amd64/src/database/sql/driver/`）

---

## 1. `database/sql/driver` インターフェースの実装状況

`minigo inspect impl --in modernc.org/sqlite` で Go 1.27.3 の `database/sql/driver` の公開インターフェース全30種を調べた結果。

### ドライバ本体が実装しているインターフェース（23個）

| `database/sql/driver` インターフェース | 実装型（定義箇所） | 主なメソッドの根拠（ファイル:行） |
| --- | --- | --- |
| `Driver` | `*sqlite.Driver`（`driver.go:56`） | `Open` (`driver.go:297`) |
| `Connector` | `*sqlite.connector`（`connector.go:94`） | `Connect` (`connector.go:104`), `Driver` (`connector.go:115`)。※`NewConnector` (`connector.go:78`) が返す |
| `Conn` | `*sqlite.conn`（`conn.go:23`） | `Prepare` (`conn.go:1243`), `Close` (`conn.go:1074`), `Begin` (`conn.go:1055`) |
| `ConnPrepareContext` | `*sqlite.conn`（`conn.go:23`） | `PrepareContext` (`conn.go:1537`) |
| `ConnBeginTx` | `*sqlite.conn`（`conn.go:23`） | `BeginTx` (`conn.go:1527`) |
| `Pinger` | `*sqlite.conn`（`conn.go:23`） | `Ping` (`conn.go:1516`) |
| `Execer`（非推奨） | `*sqlite.conn`（`conn.go:23`） | `Exec` (`conn.go:1218`) |
| `ExecerContext` | `*sqlite.conn`（`conn.go:23`） | `ExecContext` (`conn.go:1547`) |
| `Queryer`（非推奨） | `*sqlite.conn`（`conn.go:23`） | `Query` (`conn.go:1320`) |
| `QueryerContext` | `*sqlite.conn`（`conn.go:23`） | `QueryContext` (`conn.go:1557`) |
| `SessionResetter` | `*sqlite.conn`（`conn.go:23`） | `ResetSession` (`conn.go:1118`) |
| `Validator` | `*sqlite.conn`（`conn.go:23`） | `IsValid` (`conn.go:1128`) |
| `Result` | `*sqlite.result`（`result.go:7`） | `LastInsertId` (`result.go:27`), `RowsAffected` (`result.go:36`) |
| `Stmt` | `*sqlite.stmt`（`stmt.go:17`） | `Close` (`stmt.go:64`), `NumInput` (`stmt.go:275`), `Exec` (`stmt.go:82`), `Query` (`stmt.go:284`) |
| `StmtExecContext` | `*sqlite.stmt`（`stmt.go:17`） | `ExecContext` (`stmt.go:478`) |
| `StmtQueryContext` | `*sqlite.stmt`（`stmt.go:17`） | `QueryContext` (`stmt.go:488`) |
| `Rows` | `*sqlite.rows`（`rows.go:20`） | `Columns` (`rows.go:117`), `Close` (`rows.go:96`), `Next` (`rows.go:129`) |
| `RowsColumnTypeScanType` | `*sqlite.rows`（`rows.go:20`） | `ColumnTypeScanType` (`rows.go:342`) |
| `RowsColumnTypeDatabaseTypeName` | `*sqlite.rows`（`rows.go:20`） | `ColumnTypeDatabaseTypeName` (`rows.go:282`) |
| `RowsColumnTypeLength` | `*sqlite.rows`（`rows.go:20`） | `ColumnTypeLength` (`rows.go:298`) |
| `RowsColumnTypeNullable` | `*sqlite.rows`（`rows.go:20`） | `ColumnTypeNullable` (`rows.go:324`) |
| `RowsColumnTypePrecisionScale` | `*sqlite.rows`（`rows.go:20`） | `ColumnTypePrecisionScale` (`rows.go:335`) |
| `Tx` | `*sqlite.tx`（`tx.go:15`） | `Commit` (`tx.go:45`), `Rollback` (`tx.go:71`) |

補足: `minigo inspect impl` では、ドライバ本体の型以外に次のテスト用・サンプル用・サブパッケージの型・インターフェースも一致した。
- `ExecerContext` / `QueryerContext`: インターフェース `sqlite.ExecQuerierContext`（`sqlite.go:714`、両方を埋め込み）
- `Connector`: `*countingConnector`（`connector_test.go:129`）、`*wrappingConnector`（`connector_test.go:208`）、`*tracingConnector`（`examples/connector/main.go:37`）
- `Conn`: `unwrappingConn`（`connector_test.go:189`）、`opaqueConn`（`connector_test.go:196`）、`nilUnwrapConn`（`connector_test.go:201`）
- `Tx`: `*updaterTableX`（`module_test.go:889`）、インターフェース `vtab.Transactional`（`vtab/vtab.go:112`）

※ `modernc.org/sqlite@v1.62.0` には `var _ driver.X = ...` 形式のコンパイル時チェックは置かれていない。

### 実装していないインターフェース（公開7個）

| `database/sql/driver` インターフェース | 定義箇所（Go 1.27.3） | 補足 |
| --- | --- | --- |
| `DriverContext` | `driver.go:105` | `(*Driver).OpenConnector` はなく、代わりにトップレベル関数 `sqlite.NewConnector(dsn)`（`connector.go:78`）を提供する |
| `NamedValueChecker` | `driver.go:404` | 実装型なし |
| `ColumnConverter` | `driver.go:416` | 実装型なし（非推奨） |
| `RowsColumnScanner` | `driver.go:458` | 実装型なし（Go 1.27 で存在） |
| `RowsNextResultSet` | `driver.go:474` | 実装型なし |
| `ValueConverter` | `types.go:31` | 実装型なし |
| `Valuer` | `types.go:44` | 実装型なし |

（※非公開の `decimalDecompose`（`types.go:301`）も実装型なし。）

---

## 2. context キャンセル時の SQLite 処理中断の呼び出しの流れ

`modernc.org/sqlite@v1.62.0` は、`interruptOnDone`（`sqlite.go:84`）内で次の **3つの機構** を組み合わせて中断する。

1. **進捗ハンドラ**: `sqlite3.Xsqlite3_progress_handler(c.tls, c.db, 1000, cFuncPointer(canceledProgress), c.db)`（`sqlite.go:101`）で1000 VMステップごとに `canceledProgress`（`sqlite.go:142`）を呼び、`cancellationFlags` 経由で `c.canceled` が 1 なら非ゼロを返して中断させる（最初のアクティブVM起動前に届いた `sqlite3_interrupt` が SQLite 側でクリアされるのを補うため）。
2. **監視 goroutine + `sqlite3_interrupt`**: `<-ctx.Done()` を受信すると、`atomic.CompareAndSwapInt32(done, 0, 1)` で競合を防いだ上で `c.canceled.Store(1)` を立て、`(*conn).interrupt(c.db)`（`conn.go:877`）→ 新規 `libc.NewTLS()` → `sqlite3.Xsqlite3_interrupt(tls, pdb)`（`conn.go:891`）を呼ぶ。
3. **ロック待ちの中断**: `c.waitCtx = ctx` と `c.ensureBusyHandler()`（`busy.go:28`）により、
   - `busy_timeout` 待機中は `busyHandler`（`busy.go:48`）の `select { case <-ctx.Done(): ... c.canceled.Store(1); return 0 }` で待機を打ち切る。
   - `SQLITE_LOCKED_SHAREDCACHE` 待機中は `(*conn).step`（`conn.go:451`）→ `(*conn).retry`（`conn.go:475`）で `context.AfterFunc(ctx, func() { ctxWoke = m.wake(); ... })` により `sqlite3_unlock_notify` の待機を解除し、`ctx.Err()` を返す。

### `ExecContext` の流れ

1. `(*conn).ExecContext`（`conn.go:1547`）
2. → `(*conn).exec`（`conn.go:1227`）
   - まず `(*conn).prepare`（`conn.go:1252`）→ `(*conn).newStmtContext`（`conn.go:1260`）。ここで既に `ctx.Done()` なら `ctx.Err()` を返し、`c.waitCtx = ctx` と `c.ensureBusyHandler()` を設定して `newStmt` 中のロック待ち（`busyHandler` / `retry`）もキャンセル可能にする。
   - 次に `(*stmt).exec`（`stmt.go:95`）。（`Stmt.ExecContext` 経由の場合は `(*stmt).ExecContext` (`stmt.go:478`) → `(*stmt).exec` (`stmt.go:95`)。）
3. `(*stmt).exec`（`stmt.go:95`）内:
   - 冒頭で既に `ctx.Done()` なら即 `ctx.Err()` を返す（`stmt.go:100-104`）。
   - `defer interruptOnDone(ctx, s.c, &done)()`（`stmt.go:105`）で進捗ハンドラ登録・`waitCtx`/`ensureBusyHandler` 設定・監視 goroutine 起動を行う（`sqlite.go:84-126`）。
   - `s.c.step(s.pstmt)`（単一文パス `stmt.go:147`、または複数文フォールバックパス `stmt.go:216`）→ `sqlite3.Xsqlite3_step`（`conn.go:453`）。`SQLITE_LOCKED_SHAREDCACHE` のときは `(*conn).retry`（`conn.go:455` → `conn.go:475`）。`SQLITE_ROW` が返る場合（DML RETURNING など）はループ内で `atomic.LoadInt32(&done) != 0` も確認する（`stmt.go:158` / `stmt.go:227`）。
   - **キャンセル発生時**: 監視 goroutine（`sqlite.go:113-126`）が `c.canceled.Store(1)` → `(*conn).interrupt(c.db)`（`conn.go:877`）→ `sqlite3.Xsqlite3_interrupt(tls, pdb)`（`conn.go:891`）を呼ぶ。VM 実行中は 1000 ステップごとに `canceledProgress`（`sqlite.go:142`）も `c.canceled` を読んで中断させる。ロック待ち中は `busyHandler`（`busy.go:48`）または `retry` の `context.AfterFunc`（`conn.go:499`）が待機を終わらせる。
   - 終了時の `defer`（`stmt.go:109-125`）で `atomic.LoadInt32(&done) != 0 || s.c.canceled.Load() != 0` なら戻り値を `nil, ctx.Err()` に上書きする。
   - `interruptOnDone` が返した cleanup 関数（`sqlite.go:129-139`）が `done = 1` を設定し、`donech` を閉じ、進捗ハンドラを解除（`interval = 0`）し、`c.waitCtx` を復元する。

### `QueryContext` の流れ

1. `(*conn).QueryContext`（`conn.go:1557`）
2. → `(*conn).query`（`conn.go:1329`）
   - まず `(*conn).newStmtContext`（`conn.go:1260`）。`ExecContext` と同様に事前キャンセル確認と `prepare` 中のロック待ちキャンセルを行う。
   - 次に `(*stmt).query`（`stmt.go:288`）。（`Stmt.QueryContext` 経由の場合は `(*stmt).QueryContext` (`stmt.go:488`) → `(*stmt).query` (`stmt.go:288`)。）
3. `(*stmt).query`（`stmt.go:288`）内（最初の `step` まで）:
   - 冒頭で既に `ctx.Done()` なら即 `ctx.Err()` を返す（`stmt.go:293-297`）。
   - `defer interruptOnDone(ctx, s.c, &done)()`（`stmt.go:298`）で `ExecContext` と同じく、進捗ハンドラ登録・`waitCtx`/`ensureBusyHandler` 設定・監視 goroutine 起動を行う（`sqlite.go:84-126`）。
   - `s.c.step(s.pstmt)`（単一文パス `stmt.go:341`、または複数文パス `stmt.go:411`）→ `sqlite3.Xsqlite3_step`（`conn.go:453`）。`SQLITE_LOCKED_SHAREDCACHE` のときは `(*conn).retry`（`conn.go:475`）。
   - **キャンセル発生時**: `ExecContext` と同じく、`c.canceled.Store(1)` → `(*conn).interrupt(c.db)`（`conn.go:877`）→ `sqlite3.Xsqlite3_interrupt(tls, pdb)`（`conn.go:891`）、`canceledProgress`（`sqlite.go:142`）、`busyHandler`（`busy.go:48`）、`retry`（`conn.go:475`）で中断される。
   - 終了時の `defer`（`stmt.go:302-322`）で `done != 0 || s.c.canceled.Load() != 0` なら、既に作った `r` を `r.Close()` したうえで `nil, ctx.Err()` に上書きする。
   - `interruptOnDone` の cleanup（`sqlite.go:129-139`）は `stmt.query` が `driver.Rows` を返す時点で走る（以降の行走査中に `interruptOnDone` の goroutine や進捗ハンドラは動いていない）。
4. **`driver.Rows` 返却後（`rows.Next` / `rows.Close`）**:
   - `newRows`（`rows.go:59`）が `r.ctx = ctx` を保持する。
   - `(*rows).Next`（`rows.go:129`）→ `(*rows).step`（`rows.go:265`）→ `(*conn).withWaitCtx`（`conn.go:1291`）→ `(*conn).step`（`conn.go:451`）。
   - `(*rows).Close`（`rows.go:96`）→ `(*conn).withWaitCtx`（`conn.go:1291`）→ `reset`/`clearBindings` または `finalize`。
   - `withWaitCtx` は `c.waitCtx` と `c.ensureBusyHandler()` のみを設定するため、`Rows` 返却後は **ロック待ち（`busyHandler` / `retry`）だけが `ctx` を監視する**（`sqlite3_interrupt` や進捗ハンドラは呼ばない。`conn.go:1289-1290` のコメント参照）。

---

## 3. DSN で指定できるクエリパラメータ一覧と処理関数

`minigo inspect refs --in modernc.org/sqlite net/url.ParseQuery` で確認したところ、ドライバ内でクエリパラメータを解析している関数は `sqlite.go` の 5 関数のみ（`getVFSName`, `applyDQSConfig`, `getDefensiveMode`, `getErrorRcMode`, `applyQueryParams`）。DSN から `?` 以降を取り出す箇所は `newConn`（`conn.go:80-91`）と `dsnQuery`（`connector.go:120`）。

### ドライバが直接解釈するパラメータ

| パラメータ（別名） | 処理する関数（ファイル:行） | 呼び出し元 | 備考 |
| --- | --- | --- | --- |
| `vfs` | `getVFSName`（`sqlite.go:149`） | `newConn`（`conn.go:83`）、`NewConnector`（`connector.go:85`） | 異なる値の重複指定はエラー。`c.openV2` の `zVfs` に渡される（`conn.go:117`）。`file:` なしの通常ファイル名でも有効 |
| `_error_rc` | `getErrorRcMode`（`sqlite.go:261`） | `newConn`（`conn.go:99`） | `sqlite3_open_v2` 前に解析し `c.errorRcMode` に保存 |
| `_defensive` | `getDefensiveMode`（`sqlite.go:215`）、`applyDefensiveConfig`（`sqlite.go:237`） | `newConn`（`conn.go:103, 155`） | 重複指定はエラー。`applyQueryParams`（`conn.go:170`）にも渡され `_journal_mode=OFF` / `_journal=OFF` との併用を拒否する |
| `_dqs` | `applyDQSConfig`（`sqlite.go:179`） | `newConn`（`conn.go:165`） | `false` 系なら `SQLITE_DBCONFIG_DQS_DDL` と `SQLITE_DBCONFIG_DQS_DML` をオフ。PRAGMA 実行前に適用 |
| `_busy_timeout`（`_timeout`） | `applyQueryParams`（`sqlite.go:349, 461`） | `newConn`（`conn.go:170`） | `dsnPick` で別名優先。`pragma busy_timeout = ...` を最初に実行 |
| `_auto_vacuum`（`_vacuum`） | `applyQueryParams`（`sqlite.go:356, 470`） | `newConn`（`conn.go:170`） | `dsnPick` で別名優先。`0`/`NONE`/`1`/`FULL`/`2`/`INCREMENTAL`。`_pragma` より先に実行 |
| `_pragma`（複数可） | `applyQueryParams`（`sqlite.go:341, 476-496`） | `newConn`（`conn.go:170`） | `StrictPragmas` が有効なら単一文チェック（`singleStatement`）。`busy_timeout` を先頭にし、残りは小文字辞書順で `pragma <v>` を実行 |
| `_foreign_keys`（`_fk`） | `applyQueryParams`（`sqlite.go:363, 499`） | `newConn`（`conn.go:170`） | `dsnPick` + `dsnBool` |
| `_journal_mode`（`_journal`） | `applyQueryParams`（`sqlite.go:369, 505`） | `newConn`（`conn.go:170`） | `dsnPick` + `dsnEnum`（`DELETE`/`TRUNCATE`/`PERSIST`/`MEMORY`/`WAL`/`OFF`）。`_defensive=1` 時の `OFF` は拒否 |
| `_synchronous`（`_sync`） | `applyQueryParams`（`sqlite.go:386, 511`） | `newConn`（`conn.go:170`） | `dsnPick` + `dsnEnum`（`0`/`OFF`/`1`/`NORMAL`/`2`/`FULL`/`3`/`EXTRA`） |
| `_query_only` | `applyQueryParams`（`sqlite.go:392, 519`） | `newConn`（`conn.go:170`） | `dsnBool`。最後に実行 |
| `_time_format` | `applyQueryParams`（`sqlite.go:398`） | `newConn`（`conn.go:170`） | `writeTimeFormats`（`conn.go:248`）で検証し `c.writeTimeFormat` を設定 |
| `_time_integer_format` | `applyQueryParams`（`sqlite.go:405`） | `newConn`（`conn.go:170`） | `unix`/`unix_milli`/`unix_micro`/`unix_nano`。`c.integerTimeFormat` を設定 |
| `_timezone` | `applyQueryParams`（`sqlite.go:419`） | `newConn`（`conn.go:170`） | `time.LoadLocation` で検証し `c.loc` を設定 |
| `_txlock` | `applyQueryParams`（`sqlite.go:427`） | `newConn`（`conn.go:170`） | `deferred`/`immediate`/`exclusive`（大小文字無視）。`c.beginMode` を設定 |
| `_inttotime` | `applyQueryParams`（`sqlite.go:435`） | `newConn`（`conn.go:170`） | `strconv.ParseBool`。`c.intToTime` を設定 |
| `_texttotime` | `applyQueryParams`（`sqlite.go:444`） | `newConn`（`conn.go:170`） | `strconv.ParseBool`。`c.textToTime` を設定 |

（※ `applyQueryParams` の補助関数は `dsnPick` (`sqlite.go:283`), `dsnBool` (`sqlite.go:294`), `dsnEnum` (`sqlite.go:303`)。）

### SQLite 本体が解釈する URI パラメータ

`driver.go:279-296` のドキュメントに記載があり、ドライバ自体は解釈せず `c.openV2`（`conn.go:117`、`SQLITE_OPEN_URI` 付き）経由で `sqlite3_open_v2` にそのまま渡される（ただし `newConn` の `conn.go:88-90` で `file:` で始まらない DSN は `?` 以降が切り落とされるため、`file:` URI でのみ有効）。

- `mode`、`cache`、`immutable`、`nolock`、`psow`、`modeof`
