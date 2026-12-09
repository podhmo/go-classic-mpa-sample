# Laravel Go persistence/auth 再設計メモ

2026-12-09 時点の設計。実装の正ではなく、Laravel ORM/model・auth/session へ移るための変換設計。upstream v0.3.0 の `docs/models.md`、`docs/database.md`、`docs/schema.md`、`docs/session.md`、`docs/authentication.md`、`docs/hashing.md` と `auth/users.go`、`db/values.go` を確認した。

## 結論

Laravel Go で最初から書いた形に寄せるため、persistence/auth は次を目標にする。

1. DB connection は Laravel の `db/sqlite` driver を authoritative にする。
2. table ごとの hand-written SQL は段階的に `models/` + query builder へ移し、複雑な一覧検索や FTS 相当だけ query builder/raw SQL に残す。
3. browser login session は Laravel `auth.Session[models.User]` を authoritative にする。
4. legacy `internal/store` は移行中の implementation detail に留め、新規 browser feature からは参照しない。
5. timestamp は Laravel が読める SQLite datetime text に正規化する。integer unix seconds/nanoseconds を Laravel model に直接読ませる近道は取らない。

## 確認済みの制約

- Laravel SQLite driver は modernc.org/sqlite 上にあり、`_time_format=sqlite`、UTC、immediate transaction、WAL を設定する。
- Laravel は `time.Time` を SQLite では UTC の `2006-01-02 15:04:05.999999999` 形式 text として bind する。
- Laravel の SQLite time scan は `time.Time` または text を受け付ける。integer unix time は `db: a time column holds a time or text` 系の error になり、現行 schema の integer timestamp を model がそのまま読めない。
- schema builder の `Timestamp` / `Timestamps()` は SQLite では `datetime` 型を使う。
- migration は forward-only。`schema` / `db` / `model` の呼び出しには migration transaction の `ctx` を渡す。
- model/query builder は `db.Transaction` の `ctx` を渡したときだけ同じ transaction に乗る。`r` を渡すと transaction 外になる。
- SQLite は row-level `LockForUpdate` をサポートしないが、single writer なので contested transaction は retry で扱う、と upstream docs は説明する。
- Laravel auth の password hash は bcrypt。現行 zatudan は argon2id PHC string なので bulk conversion はできない。
- Laravel database session driverの table 名は `SESSION_TABLE` / `cfg.Session.Table` で変えられる。現行 legacy `sessions` table と衝突するため、Laravel 側は `laravel_sessions` を使うのが安全である。

## timestamp conversion matrix

| column群 | 現行 | 意味 | 変換先 | 方針 |
| --- | --- | --- | --- | --- |
| `workspaces.created_at` | integer unix seconds | wall clock | datetime text | `datetime(created_at, 'unixepoch', 'utc')` で変換 |
| `users.created_at` | integer unix seconds | wall clock | datetime text | 同上 |
| `sessions.created_at/expires_at` | integer unix seconds | legacy auth session | 移行後削除 | Laravel auth session へ置き換える。datetime 化しない |
| `api_tokens.created_at` | integer unix seconds | credential issue time | datetime text | API token を残す間だけ変換。authoritative owner は後述 |
| `issues.created_at/updated_at` | integer unix seconds | wall clock / activity time | datetime text | 同上 |
| `comments.created_at/edited_at/hidden_at` | integer unix seconds / nullable | wall clock / moderation time | nullable datetime text | NULL を保って変換 |
| `discussions.created_at/updated_at` | integer unix seconds | wall clock / activity time | datetime text | 同上 |
| `discussion_threads.created_at/edited_at/hidden_at` | integer unix seconds / nullable | wall clock / moderation time | nullable datetime text | NULL を保って変換 |
| `discussion_comments.created_at/edited_at/hidden_at` | integer unix seconds / nullable | wall clock / moderation time | nullable datetime text | NULL を保って変換 |
| `pull_requests.created_at/updated_at/closed_at` | integer unix seconds / nullable | wall clock | nullable datetime text | NULL を保って変換 |
| `pull_requests.merging_at` | integer unix nano | merge reservation lease token 兼時刻 | `merge_token` + `merge_expires_at` datetime | **implemented**。timestamp にそのまま写さず token/expiryへ分離した |
| `pr_comments.created_at/edited_at/hidden_at` | integer unix seconds / nullable | wall clock / moderation time | nullable datetime text | NULL を保って変換 |
| `changes.created_at` | integer unix seconds | purge 用 wall clock | datetime text | ordering 自体は `seq` を使う。datetime化してよい |

重要なのは `merging_at` だけが wall-clock timestamp ではないこと。現在は予約時刻と ownership token を 1 つの integer に詰めている。Laravel 化では `merge_token INTEGER`（random int64）と `merge_expires_at datetime` に分け、期限切れ判定と ownership 判定を分離する。これで datetime precision の丸めが token equality を壊す問題を避けられる。

## transaction ownership matrix

| operation | 現行 owner | Laravel 化後の owner | 注意 |
| --- | --- | --- | --- |
| issue/comment create/update/delete/hide | `internal/store` が mutation + `changes` insert を 1 tx で実行 | `actions/issues.go` または model hook から呼ばれる domain action。`db.Transaction` の `ctx` で write と change insert をまとめる | handler から `r` を渡して transaction 外 write しない |
| discussion/thread/reply mutation | 同上 | `actions/discussions.go` | answer unique partial index は DB constraint のまま |
| pull close/reopen | `internal/store` + git resolution は action | `actions/pulls.go` は git resolution → db transaction の順序を保つ | git操作を DB transaction 内に入れない |
| pull merge reservation | `ReserveMerge`/`ReleaseMerge`/`MarkMerged` | `actions/pulls.go` が `db.TransactionWithAttempts` 相当で短い reservation write を行う | git merge は transaction 外。結果 write だけ transaction |
| `changes` atomic write | `commitTx` | 専用 `actions.RecordChange` helper を transaction ctx 経由で呼ぶ | listener/event dispatch ではなく SQLite cross-process watch contract を優先 |
| optimistic concurrency | `version = version + 1 WHERE version = ?` | model save より query builder の conditional update が自然 | model hookに寄せず、legacy contractを明示する |
| workspace delete | cascading delete + change insert | action + transaction | last workspace guardはdomain error |

## schema migration 方針

integer timestamp と datetime text が混ざると SQLite の type ordering と text orderingが混ざり、range/sort/comparisonが壊れる。そのため「片方の実装が integer、もう片方が datetime」の dual-write はしない。

順序は次が安全。

1. ~~legacy `internal/store` の時間境界を `time.Time` のまま保ちつつ、SQLite への encoding だけ Laravel compatible datetime text に変える migration を作る。~~ **done (schema v9)**
2. ~~同じ migration で integer unix seconds を datetime textへ一括変換する。~~ **done (schema v9)**
3. ~~legacy store の reader/writer を datetime text だけに揃える。この時点ではまだ hand-written SQL だが、Laravel model/query builder からも同じ行を読める。~~ **done。`nullSQLiteTime` は upstream `db/values.go` と同じ layout set を読む**
4. ~~`merging_at` だけは datetime 化せず、別 migration で `merge_token`/`merge_expires_at` へ分離する。~~ **done (schema v8)**
5. resource ごとに model/action へ移す。table を1つ移すたびに legacy store method を消す。
6. 全 resource 移行後に legacy `sessions` と `password_hash` の撤去可否を判断する。

これは big-bang rewrite を避けつつ、dual-writeの破壊的な混在も避ける順序である。fresh DB では最初から datetime schema、既存 DB では conversion migration、という2経路を同じ forward migration 内で分岐させるか、Laravel migration の初期 schema を final shape で作り legacy conversion migration を別に持つかは実装時に決める。ただし upstream の forward-only rule により、shared/productionで一度実行した migration file は書き換えない。


### master data seeding

default workspace/discussion categoriesはdomain actionではなくreference dataなので、upstream skeletonに合わせてroot `database/seeders` をownerにする。server startupと `init` は `seeders.EnsureMasterData` を呼び、demo dataだけはopt-in mock dataとしてlegacy store側に残す。shared labelはまだlegacy schema DDLのschema dataである。

### change watcher

live updateの `changes` tableはresource modelではなく volatile invalidation hintなのでmodel化しない。write側はmutation transaction内の `actions.RecordChange`、production serverのread/purge/polling側は `actions.LatestChangeSeq` / `ListChanges` / `PurgeChanges` / `WatchChanges` を使う。classic storeの同名methodは比較corpus専用として残る。

## auth/password/session migration

### users/password

現行 `users.password_hash` は argon2id PHC stringで、Laravel auth は bcryptを使う。argon2id -> bcrypt は平文なしに変換できないため、次の段階移行にする。

1. `users.password` nullable bcrypt column を追加する。legacy `password_hash` は残す。**implemented (legacy schema v10)**
2. 新規 register は bcryptで `password` を作る。**implemented**。入力上限は旧来の256 runeではなく bcrypt の72バイト制限に寄せる。
3. login は移行期間だけ custom flow にする。**implemented。custom verification後に `model.Find` で実体を読み、Laravel `auth.Login` へ接続する**
   - `password` がある場合は `hash.Check` または `auth.Validate` 相当で bcrypt を検証する。
   - ない場合は legacy argon2id verifierで `password_hash` を検証し、成功時だけ平文から bcryptを作って `password` に保存する。
   - 72バイトを超える legacy password は bcryptへ変換できないため、login は通すが migration せず Argon2id hash を残す。password change/reset導入時に解消する。
   - bcrypt保存後に `auth.Login` する。
4. 長期的に legacy `password_hash` を残すかは運用判断。全員の再ログインを待てないなら残りアカウントは password reset対象にする。zatudan は local self-hosted appなので、強制再設定より login-time migration を優先する。

`auth.ModelUsers` 自体には password verification algorithmを差し替える extension point がない。したがって移行期間の login handler では `auth.Attempt` に直接任せず、上記 custom verification後に `auth.Login` を使う。bcrypt移行完了後は `auth.Attempt` へ寄せられる。現在は `actions.AuthenticateUser` が model query/updateを直接行い、legacy Argon2id hashの検証とbcrypt移行を担う。

### browser session

現行 browser login は legacy opaque token cookie `session` + legacy `sessions` table。Laravel の `StartSession` とは別物で、現在は CSRF/flashだけが `zatudan_laravel_session` に載っている。

目標は Laravel `auth.Session[models.User]`。移行は次。

1. ~~Laravel session driverを `database` にし、table は `laravel_sessions` にする。legacy `sessions` と衝突させない。~~ **done**。
2. ~~`models.User` に `AuthIdentifier`/`AuthPassword`/`AuthRememberToken` を実装する。`Password`/`RememberToken` は `json:"-"`。~~ **done**。`password` は login-time migration期間中 nullableなので model fieldは `*string`。
3. ~~`bootstrap` の web middlewareに `auth.Session[models.User]{Username: "name"}` を追加する。~~ **done**。session lifetimeは legacy parityで30日、cookieは browser-session cookie (`ExpireOnClose=true`) にする。
4. ~~移行期間だけ、Laravel sessionに userがいなくて legacy cookieが有効なら legacy storeで userを引き、`auth.Login` へ橋渡しする middlewareを入れる。成功後はlegacy cookie/sessionを失効させる。~~ **done** (`support/authbridge`)。
5. ~~logout は `auth.Logout` に移し、legacy tokenless logout contractは移行期間 middlewareだけが担う。~~ **done**。login/register も credential verification/user creation後に直接 `auth.Login` し、legacy session rowを新規発行しない。logoutは tokenless same-origin formを許すため CSRF exemptionを残すが、bridgeは除外して cross-origin check前に legacy session migration writeを起こさないようにする。
6. ~~remember-me login~~ **done**。login formの `remember` checkboxを `auth.Login` へ渡し、framework標準の400日 `remember_web` cookieでsession失効後の再認証を行う。register後の即時loginはrememberしない。uncheckedがredirect-backでcheckedへ戻らないよう、templateにはhidden `remember=0` を前置する。

### API token

`api_tokens` は browser sessionとは別なので、auth移行と同じ migrationで壊さない。token本体は現行どおり plaintextではなくSHA-256 hashだけを保存する。production APIのper-user token解決、CLI local modeのissue/list/revoke、server startupのtoken存在確認は `actions/api_tokens.go` へ移行済み。hash string primary keyにEloquent風modelを無理に当てはめず、Laravel query builder/raw SQLと `models.User` lookupを組み合わせる。`/api/v1` route owner自体はまだlegacy compatibility packageである。

## model 化の順序

依存が少なく、写経ではなく価値がある順。

1. `models/user.go` — auth providerとlayout user resolutionの基盤。**done**。browser register/loginのusers write/readも `actions/accounts.go` の Laravel model操作へ移し、legacy storeの `CreateUser`/`AuthenticateUser` は production browser authのsystem of recordではなくなった。
2. `models/workspace.go` / `models/label.go` — workspaceはbrowser create/deleteのmodel action化・ `model.Unique` 移行・browser list/delete readの `WithCount` model projection化が済み、mutationと `changes` insertは `db.TransactionWithAttempts` に入った。browser scoped route、workspaceless compatibility redirect、production API/CLIのworkspace read/writeもmodel/action化済み。labelはbrowser managementのread/writeをmodel/action化済みで、optimistic concurrencyもLaravel query builder上に移行済み。production API/CLIのvisible label read/name resolutionもmodel projection化済み。issue/discussion attachmentのwrite経路も含め、production API/CLIのlabel writeはmodel/action化済み。
3. `models/issue.go` / `models/comment.go` — issue create/update/delete/statusとcomment create/edit/delete/hideはmodel/query-builder action化済みで、label linkや楽観lock、no-op timestamp、 `changes` hintもtransaction内。production API/CLIのissue/comment read projectionとwrite compatibilityはmodel/action化済み。legacy session/table撤去、route model解決の更なる整理は未着手。
4. `models/discussion.go` / thread/reply — browser read/writeに加え、production API/CLI compatibilityのdiscussion list/detail/category/thread/reply/answer/moderationもmodel/action化済み。label attachmentとAPI/CLI label writeは未着手。
5. `models/pull_request.go` / `models/pr_comment.go` — browser read/writeに加え、production API/CLI compatibilityのlist/detail/comment/create/update/delete/close/reopen/merge reservation/merge recordingもmodel/action化済み。API merge本体のgit操作は従来どおりtransaction外の副作用で、reservationとstatus writeだけをLaravel transactionへ寄せる。

一覧の complex filter/search は model relationshipに無理に寄せず、query builder/raw SQLでよい。upstreamも expressiveでない repository abstractionを推奨しない。自然なのは「単純CRUDはmodel、resource固有の複雑なread modelはresource近くのquery function」である。

## 実装済みになった question

- Laravel migrationは server startupでは自動実行されないが、zatudanは database open時の自動 migrationを operational contractにしている。移行期間は bootstrap構築直後に `db.Migrator` を app-scoped contextで実行し、`zatudan init` も同じ Laravel migrationを通す。`session.CreateTable` は `SESSION_TABLE` equivalentの `cfg.Session.Table` を scoped configから読むので、app contextなしで migration helperを呼ぶと default `sessions` tableを作ってしまう。

- legacy table declarationが INTEGER のままでも、conversion後の値は数値として解釈できない text なので SQLite は text として保持する。Laravel側は column declarationではなく `time.Time`/text を decode する custom scannerを持つため、encoding正規化だけで model読取りの前提は満たせる。table rebuildによる宣言型変更は後回しでよい。

## 未解決 question

- ~~Laravel cookie/session encryption keyは現在も bootごとの random keyである。~~ **解決**。`APP_KEY` を最優先とし、未設定なら SQLite fileと同じ directoryの `<db>.key`（0600）へ初回生成した keyを保存する。keyをDBへ入れないことで、DB dumpだけでは encrypted cookie payloadを復号しにくくする。memory DB/storybook では従来どおり ephemeral key。

- Laravel migration runnerと既存 `PRAGMA user_version` は当面併存する。`migrations` tableは Laravel-owned、legacy schema versionは `PRAGMA user_version` のまま。legacy store側の resourceが全て Laravel model migrationへ移った時点で user_version bridgeを撤去する設計が必要。
- server/init/feature testの本番構成では `bootstrap.OpenDatabase` が Laravel sqlite driverで1つの poolを開き、legacy storeは `store.FromDB` で同じ poolを使う。同じ fileを開くだけでは `db.Transaction` を共有できないため、model write移行の前提はこの shared poolである。ただし現行 legacy store methodsはまだ自分で `BeginTx` するので、transaction ownershipの移行は resourceごとの後続課題。
- SQLite file path は `zatudan -db` flag優先。bootstrapへ `DatabaseURL` を明示注入する方針にした。`DATABASE_URL` へ寄せるかは config ownership整理時に再判断する。
- changes tableは Laravel event/listenerではなく現行 cross-process contractを維持する。model eventへ置き換えるとCLI processからのwriteを捕捉できないので置き換えない。
