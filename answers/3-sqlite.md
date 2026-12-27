# 課題3: `modernc.org/sqlite` v1.62.0 の調査

対象は `go.mod` の `modernc.org/sqlite v1.62.0` です。ファイル名は module cache 内の `modernc.org/sqlite@v1.62.0` 相対です。

## 1. `database/sql/driver` interface の実装

### 実装しているもの

| interface | 実装型 | 根拠 |
| --- | --- | --- |
| `driver.Driver` | `*Driver` | compile assertion `sqlite.go:32`、型 `driver.go:56`、`Open` `driver.go:297` |
| `driver.Connector` | `*connector` | compile assertion `sqlite.go:31`、型 `connector.go:94`、`Connect` `connector.go:104`、`Driver` `connector.go:115` |
| `driver.Conn` | `*conn` | compile assertion `sqlite.go:30`、型 `conn.go:23`、`Begin` `conn.go:1055`、`Close` `conn.go:1074`、`Prepare` `conn.go:1243` |
| `driver.Execer`（deprecated） | `*conn` | compile assertion `sqlite.go:34`、`Exec` `conn.go:1218` |
| `driver.Queryer`（deprecated） | `*conn` | compile assertion `sqlite.go:36`、`Query` `conn.go:1320` |
| `driver.ExecerContext` | `*conn` | `ExecContext` `conn.go:1547` |
| `driver.QueryerContext` | `*conn` | `QueryContext` `conn.go:1557` |
| `driver.ConnPrepareContext` | `*conn` | `PrepareContext` `conn.go:1537` |
| `driver.ConnBeginTx` | `*conn` | `BeginTx` `conn.go:1527` |
| `driver.Pinger` | `*conn` | `Ping` `conn.go:1516` |
| `driver.SessionResetter` | `*conn` | `ResetSession` `conn.go:1118` |
| `driver.Validator` | `*conn` | `IsValid` `conn.go:1128` |
| `driver.Stmt` | `*stmt` | compile assertion `sqlite.go:44`、型 `stmt.go:17`、`Close` `stmt.go:64`、`Exec` `stmt.go:82`、`NumInput` `stmt.go:275`、`Query` `stmt.go:284` |
| `driver.StmtExecContext` | `*stmt` | `ExecContext` `stmt.go:478` |
| `driver.StmtQueryContext` | `*stmt` | `QueryContext` `stmt.go:488` |
| `driver.Tx` | `*tx` | compile assertion `sqlite.go:45`、型 `tx.go:15`、`Commit` `tx.go:45`、`Rollback` `tx.go:71` |
| `driver.Result` | `*result` | compile assertion `sqlite.go:37`、型 `result.go:7`、`LastInsertId` `result.go:27`、`RowsAffected` `result.go:36` |
| `driver.Rows` | `*rows` | compile assertion `sqlite.go:38`、型 `rows.go:20`、`Close` `rows.go:96`、`Columns` `rows.go:117`、`Next` `rows.go:129` |
| `driver.RowsColumnTypeDatabaseTypeName` | `*rows` | compile assertion `sqlite.go:39`、`ColumnTypeDatabaseTypeName` `rows.go:282` |
| `driver.RowsColumnTypeLength` | `*rows` | compile assertion `sqlite.go:40`、`ColumnTypeLength` `rows.go:298` |
| `driver.RowsColumnTypeNullable` | `*rows` | compile assertion `sqlite.go:41`、`ColumnTypeNullable` `rows.go:324` |
| `driver.RowsColumnTypePrecisionScale` | `*rows` | compile assertion `sqlite.go:42`、`ColumnTypePrecisionScale` `rows.go:335` |
| `driver.RowsColumnTypeScanType` | `*rows` | compile assertion `sqlite.go:43`、`ColumnTypeScanType` `rows.go:342` |

`connector.go:50-61` のコメントも、connection が `ConnBeginTx`/`ConnPrepareContext`/`ExecerContext`/`QueryerContext`/`Pinger`/`SessionResetter`/`Validator` を実装することを明示しています。

### 実装していないもの

- `driver.DriverContext`: `*Driver` に `OpenConnector(name)` がありません。connector は `Driver` の method ではなく package function `NewConnector` が作ります（`connector.go:78`）。
- `driver.NamedValueChecker`: `conn`/`stmt` に `CheckNamedValue` がありません。
- `driver.ColumnConverter`（deprecated）: `stmt` に `ColumnConverter` がありません。
- `driver.RowsNextResultSet`: `rows` に `HasNextResultSet`/`NextResultSet` がありません。`rows` の row 読み取りは `Next` だけです（`rows.go:129`）。
- `driver.RowsColumnScanner`: `rows` に Go 1.27 の `NextRow`/`ScanColumn` がありません。従来の `Next` 実装です（`rows.go:129`）。
- `driver.ValueConverter`: driver 側の型としては実装していません。
- `driver.Valuer`: これは SQL 引数になるユーザー値側の interface で、この driver の接続/文/行型は実装していません。

## 2. context cancel で SQLite 処理が中断される流れ

### `ExecContext`

1. `(*conn).ExecContext` が `c.exec(ctx, query, args)` に入ります（`conn.go:1547`-`conn.go:1553`）。
2. `c.exec` は `c.prepare(ctx, query)` で文を作り、その後 `s.(*stmt).exec(ctx, args)` を呼びます（`conn.go:1227`-`conn.go:1239`）。
3. prepare 側の `newStmtContext` は、開始前に `ctx.Done()` を確認し、`c.waitCtx` を今の context に差し替え、必要なら `ensureBusyHandler` を呼びます（`conn.go:1260`-`conn.go:1282`）。prepare 中の lock wait だけを context に反応させるためで、この段階では `sqlite3_interrupt` は使いません。
4. `stmt.exec` も開始前に `ctx.Done()` を確認し、キャンセル可能な context なら `defer interruptOnDone(ctx, s.c, &done)()` を設定します（`stmt.go:95`-`stmt.go:106`）。
5. `interruptOnDone` は `sqlite3_progress_handler` を 1000 VM step ごとに設定し（`sqlite.go:92`-`sqlite.go:100`）、goroutine が `<-ctx.Done()` を待ちます。cancel を拾うと `done` を立て、`c.canceled.Store(1)` して `c.interrupt(c.db)` を呼びます（`sqlite.go:113`-`sqlite.go:123`）。
6. `c.interrupt` は競合を避けて connection を lock し、新しい libc TLS を作って `sqlite3.Xsqlite3_interrupt(tls, pdb)` を呼びます（`conn.go:877`-`conn.go:892`）。
7. 実行中の SQLite VM は `stmt.exec` 内で `s.c.step(...)` を呼び（`stmt.go:147`-`stmt.go:166`、複文 fallback では `stmt.go:218`-`stmt.go:234`）、`conn.step` が `sqlite3.Xsqlite3_step` を実行しています（`conn.go:451`-`conn.go:464`）。`sqlite3_interrupt` によりこの step が `SQLITE_INTERRUPT` 系のエラーに変わり、さらに progress handler が 1000 step ごとに `canceledProgress` を通して `c.canceled` を読みます（`sqlite.go:142`-`sqlite.go:146`）。この二重の仕組みで、interrupt が VM 開始前に消えた場合も途中で中断されます。
8. `stmt.exec` の defer は watcher が cancel を見た (`done`) か busy wait が context で終わった (`canceled`) とき、戻り値を `ctx.Err()` に置き換えます（`stmt.go:109`-`stmt.go:114`）。

ロック待ちだった場合は別経路でも止まります。`ensureBusyHandler` が SQLite の busy callback を差し替え（`busy.go:34`-`busy.go:45`）、`busyHandler` は sleep 中に `ctx.Done()` を選ぶと `c.canceled.Store(1)` して 0 を返し、retry をやめます（`busy.go:52`-`busy.go:89`）。shared-cache lock の wait は `conn.retry` が `context.AfterFunc` で mutex を起こして終了し、`ctx.Err()` を返します（`conn.go:493`-`conn.go:525`）。

### `QueryContext`

1. `(*conn).QueryContext` が `c.query(ctx, query, args)` に入ります（`conn.go:1557`-`conn.go:1563`）。
2. `c.query` は `c.newStmtContext(ctx, query)` で文を作り、`s.query(ctx, args)` を呼びます（`conn.go:1329`-`conn.go:1337`）。
3. `stmt.query` は `stmt.exec` と同じく、開始前に cancel を確認し、`defer interruptOnDone(ctx, s.c, &done)()` を設定します（`stmt.go:288`-`stmt.go:299`）。
4. 最初の行を得るまでの SQLite 実行は `s.c.step(...)` です（`stmt.go:341`-`stmt.go:342`、複文 fallback では `stmt.go:417`）。ここで実行中に cancel された場合は Exec と同じく `interruptOnDone` → goroutine → `conn.interrupt` → `sqlite3.Xsqlite3_interrupt` の流れで中断され、戻り値は `stmt.query` の defer で `ctx.Err()` に置き換わります（`stmt.go:302`-`stmt.go:310`）。
5. `SQLITE_ROW` が返ると `newRows(ctx, ...)` が rows を作ります（`stmt.go:353`-`stmt.go:360`）。rows は query の context を保持します（`rows.go:59`-`rows.go:65`）。
6. rows を返した後の `rows.Next` は `r.step()` 経由で `conn.step` を呼びます（`rows.go:129`-`rows.go:137`、`rows.go:265`-`rows.go:274`）。ここでは新しい `interruptOnDone` は張られず、`withWaitCtx` により lock wait だけが query context に反応します。したがって「初期の query 実行中」の中断機構は Exec/Query で共通ですが、rows 返却後の各行読み取りに対する SQLite interrupt は、この driver 内では初期実行時のような watcher を再設定していません。

## 3. DSN query parameter と処理関数

### driver が解釈するもの

`newConn` は query を取り出し、`vfs`/`_error_rc`/`_defensive`/`_dqs`/`applyQueryParams` の順に処理します（`conn.go:73`-`conn.go:173`）。

| parameter | 処理している関数と根拠 |
| --- | --- |
| `_pragma` | `applyQueryParams` 内で validation (`sqlite.go:340`-`sqlite.go:346`) と実行 (`sqlite.go:473`-`sqlite.go:497`) |
| `_busy_timeout`, `_timeout` | `dsnPick` (`sqlite.go:283`) で選択、validation `sqlite.go:348`-`sqlite.go:353`、PRAGMA 実行 `sqlite.go:458`-`sqlite.go:462` |
| `_foreign_keys`, `_fk` | `dsnPick`、validation `sqlite.go:362`-`sqlite.go:367`、PRAGMA 実行 `sqlite.go:499`-`sqlite.go:503` |
| `_journal_mode`, `_journal` | `dsnPick`、validation `sqlite.go:369`-`sqlite.go:383`、PRAGMA 実行 `sqlite.go:505`-`sqlite.go:509` |
| `_synchronous`, `_sync` | `dsnPick`、validation `sqlite.go:385`-`sqlite.go:390`、PRAGMA 実行 `sqlite.go:511`-`sqlite.go:515` |
| `_auto_vacuum`, `_vacuum` | `dsnPick`、validation `sqlite.go:355`-`sqlite.go:360`、PRAGMA 実行 `sqlite.go:467`-`sqlite.go:471` |
| `_query_only` | validation `sqlite.go:392`-`sqlite.go:397`、PRAGMA 実行 `sqlite.go:519`-`sqlite.go:523` |
| `_time_format` | `applyQueryParams` 内で `writeTimeFormats` を引き、`c.writeTimeFormat` に設定 (`sqlite.go:399`-`sqlite.go:405`) |
| `_time_integer_format` | `applyQueryParams` 内で値を確認し、`c.integerTimeFormat` に設定 (`sqlite.go:406`-`sqlite.go:416`) |
| `_timezone` | `applyQueryParams` 内で `time.LoadLocation` し、`c.loc` に設定 (`sqlite.go:418`-`sqlite.go:424`) |
| `_txlock` | `applyQueryParams` 内で値を確認し、`c.beginMode` に設定 (`sqlite.go:426`-`sqlite.go:432`) |
| `_inttotime` | `applyQueryParams` 内で `strconv.ParseBool` し、`c.intToTime` に設定 (`sqlite.go:434`-`sqlite.go:441`) |
| `_texttotime` | `applyQueryParams` 内で `strconv.ParseBool` し、`c.textToTime` に設定 (`sqlite.go:443`-`sqlite.go:450`) |
| `_dqs` | `applyDQSConfig` (`sqlite.go:179`-`sqlite.go:205`) |
| `_defensive` | 事前解析 `getDefensiveMode` (`sqlite.go:215`-`sqlite.go:232`)、適用 `applyDefensiveConfig` (`sqlite.go:237`-`sqlite.go:245`) |
| `_error_rc` | `getErrorRcMode` (`sqlite.go:261`-`sqlite.go:275`) |
| `vfs` | `getVFSName` (`sqlite.go:149`-`sqlite.go:164`)。値は `conn.openV2` の `zVfs` 引数に渡されます (`conn.go:940`-`conn.go:946`) |

### SQLite 自身が解釈する URI parameter

`mode`, `cache`, `immutable`, `nolock`, `psow`, `modeof`（および SQLite URI 内の `vfs`）です。これらは driver の `applyQueryParams` では処理されず、`file:` で始まる名前が `sqlite3_open_v2` にそのまま渡されることで SQLite が解釈します。分岐の説明は `driver.go:99`-`driver.go:108`、一覧の説明は `driver.go:279`-`driver.go:296`、実際の呼び出しは `conn.go:116`-`conn.go:122` と `conn.openV2` の `sqlite3.Xsqlite3_open_v2` (`conn.go:946`) です。

plain file name の場合、driver は `?` 以降を落としてから `sqlite3_open_v2` に渡すため（`conn.go:79`-`conn.go:90`）、これらの SQLite URI parameter は効きません。`file:` URI の場合は query ごと渡されます。
