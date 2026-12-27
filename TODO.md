# TODO — Go classic MPA Issue Tracker

> **Note on updating this file:** upkeep rules live in
> [`.agents/skills/todo-md/SKILL.md`](.agents/skills/todo-md/SKILL.md) —
> follow them whenever you add or complete a task. Short version: this file
> lists actionable work only (`[ ]` / `[-]`); mark finished work `[x]` — a
> periodic GC sweep (`make todo-gc`) appends such entries to `TODO-archive.md`.

Source spec: `docs/ja/prompts.md` (Go 1.27+, `net/http`, `html/template`, `database/sql`, SQLite via `modernc.org/sqlite`, no JavaScript, no web frameworks, no ORM).

Module path: `github.com/podhmo/go-classic-mpa-sample`

## To Be Implemented

- [x] **Inertia message catalog ownership boundary evaluation**: coverage testはshared/page unionへのkey存在だけを見てownership（sharedへ置くべきかpage catalogへ置くべきか）を検査しない。shared component keyがpage catalogへ迷子になるbroken caseと、page専用keyがsharedへ置かれるbytes増だけのcaseを分け、ownership enforcementを実装するか評価して [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) へ記録する。

- [x] **Inertia comment create explicit causation**: comment投稿のown echoは今はredirect応答がSSE eventより先に届くtiming依存の暗黙dedupなので、status/hide/unhideと同じopaque `cause` tokenでexplicit suppressionへ置き換える。actor側は `Comment posted.` toastのみ、他viewerでは `New comment.` が残ることをproduction build実ブラウザで確認する。

- [x] **Inertia causation echo suppression applicability boundary**: `cause` tokenによるecho suppressionは、comment edit/deleteやissue editなど全mutationへ一律に広げるべきかを評価する。suppressionが適切なのはmutation自身がflash notice toastなどdirect feedbackを返す場合だけかをhandler実装から確認し、判断を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia comment moderation causation echo suppression**: issue statusだけにあるopaque mutation causeをcomment hide/unhideにも広げ、自分のInertia mutationではvisual toastだけへ揃えてpolite SSE announcementを抑制する。他viewerでは従来どおりreload/announceされること、actor/session attributionではない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) へ記録する。

- [x] **Inertia multi-tab draft loss boundary evaluation**: issue詳細ではpartial reloadをまたぐin-memory state保持は確認済みだが、同じdraft keyを持つ別tabの投稿成功がlocalStorage draftを消す。classic markdown editor側のdraft key/posted marker semanticsと比較し、これがInertia regressionか共通product設計かを評価して [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture index density switching**: fixture gallery残件のvisual densityを小さく実装する。component variant indexへcomfortable/compact切替をhash persistence付きで追加し、compact時はindex cardのpadding/gapとgrid layoutを詰める。keyboard/accessibilityとproduction bundle非含有を確認し、検証結果を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) へ記録する。

- [x] **Inertia single-binary Vite asset embedding evaluation**: CSR-onlyでもsingle binaryへ戻せるかを、upstream `ViewFuncs` override / `inertia.Middleware.Version` override / repo-local `/build` handlerの実装形状から評価する。artifactをGo compile時にembedへ載せるpipelineが必要か、hot/dev fallbackとmanifest/version解決をどこへ置くべきかを [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia list resync announcement specificity evaluation**: issue detailのhidden foreground resyncはpure helperでnew commentだけ特別扱いへ仕様化した。issue list/workspace indexでもnew issue/workspaceなどをinferすべきか、filter/pagination/visible snapshotの曖昧さによりgeneric `Updated.`へ留めるべきかを評価し、判断を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia markdown upstream boundary residual evaluation**: 残差分のunderscore emphasis parser-order、attribute entity decoding、indent/unterminated HTML blockについて、repo-local extensionで安全に埋められる部分が本当にないかをparser probeで再評価する。upstream境界が必要ならその最小APIを具体的に [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia processing harness server-state boundary evaluation**: Vite fixtureの303 harnessはone-time result tokenを持つが、real session/cookie validation、server flash old input、実data mutationを持たない。これらをfixtureへ寄せるとprotocol/Form状態の有益な検証になるか、実サーバ検証との重複または人工的な二重実装になるかを評価し、実装判断を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia explicit programmatic visit attribution evaluation**: programmatic visit action logは同期click起因ならbutton/fixture/variantを推定できるが、click task外のasync callbackやcomponent/callback identityは自動推定できない。`PendingVisit.headers`/`data`にcaller-supplied attribution metadataを乗せられるか小さいfixtureで評価し、public contract上の限界と実装可能範囲を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia hidden resync change-kind specification**: detail pageのhidden foreground resyncはafterにだけ存在するcomment IDがあれば`New comment.`へ推定するが、comment edit/hide/remove、issue edit/status単体、複合変更との境界はinline logicのままである。pure helperへ抽出してcomponent testで仕様化し、pure added commentだけを`New comment.`、それ以外をgeneric `Issue updated.`へ揃えられるか評価する。結果を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia ConfirmDialog fixture endpoint boundary evaluation**: processing harnessはPOST 303 redirect + one-time result tokenを持つが、ConfirmDialog fixtureはfragment保持のsynthetic direct responseを使う。両者の再現対象と protocol fidelity の違いを整理し、統一すべきか使い分けるべきかを [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia advanced fixture controls evaluation**: typed controlはtext/boolean/select/numberだけで、object/array/date/color controlとcontrol外state serializationはない。現在のfixture component propsと代表stateを見直し、意味のあるconsumerがないkindを実装しない判断か、小さいconsumerがあるkindだけ実装するかを決めて [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia programmatic click attribution evaluation**: programmatic visitはbefore detailのmethod/urlからunattributed entryへ相関できるが、initiating click/component/callbackは分からない。dev-onlyなclick captureを同一task内のInertia beforeへだけ結び付ける小さいheuristicを評価し、direct/composite buttonのattributionとasync/non-Inertia clickの限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture client-side validation boundary evaluation**: action logはnetworkへ進んだsubmit/visitを追えるが、native required validationでbrowserがsubmitをblockした場合の境界は未検証である。empty required bodyの小さいfixtureを追加し、submit event/Inertia event/network request/action log entryが発生しないことを実ブラウザで確認し、client-side validation failureを追えない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia app page fixture index evaluation**: fixture galleryにはcomponent variant indexとstage width切替があるが、app page fixture indexはない。page fixtureを足すとserver route/shared props/navigation stateをcomponent fixtureより多く模倣する必要があるため、要否と代替境界を評価し、実装しない場合はその根拠を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture cancel/failure overlap ordering evaluation**: cancel単体とnetwork/HTTP failure overlapは検証済みだが、cancelled visitと他のin-flight failureが同時進行するorderingは未検証である。programmatic fixtureに小さい複合scenarioを追加し、failure-kind queueがcancelled outcomeへ誤相関しないか、current-core event ordering依存の限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture stage width evaluation**: fixture galleryはcomponent stateを1列の広いstageでしか確認できず、narrow/mobile幅でのwrapやoverflowを同じfixture stateのまま確認できない。fixture本体やapp共通CSSを変えないdev-onlyなwidth切替を小さく実装できるか評価し、shareable URLやvisual densityの限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture form-initiated cancel evaluation**: explicit cancelはprogrammatic `router.post`で検証したが、form起因のnatural cancel fixtureはまだない。`<Form>`の`onCancelToken`を使い、DOM submit captureを通るslow success formとtype=buttonのcancel controlを追加して、cancelled outcomeが実fixture/variant attribution付きで記録され、success/networkError duplicateがないことを実ブラウザで確認する。`<Form>`側にcancel APIがあるか、ref imperative handleが必要かも併せて記録する。

- [x] **Inertia fixture cancelled outcome evaluation**: fixture action logは`inertia:finish` detailの`cancelled` flagを読む実装があるが、naturalなcancelled visitを発生させるfixtureがなく未検証である。`onCancelToken`でcancel tokenを保持するprogrammatic slow visitとexplicit Cancel buttonを追加し、abort由来のnetworkError eventとfinish orderingが重複/欠落なく記録されるかを実ブラウザで評価する。実装できたらcancel semanticsとfailure-kind queueの限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture network/HTTP failure correlation evaluation**: fixture action logは`inertia:networkError`/`inertia:httpException` detailにvisit idがないためfailure kindをexact相関しない残件がある。coreのevent→finish orderingを読み、document event順序によるcurrent-core限界つき相関が小さく実装できるか評価する。dev endpointへnetwork error/HTTP 500 kindを足し、programmatic overlapで成功・validation errorと混ぜた実ブラウザ確認ができたら実装し、cancelable event抑止・ordering依存・framework internal detail依存の境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture programmatic visit correlation evaluation**: fixture galleryのautomatic action correlationはDOM submit captureを通るformだけを記録し、`router.post`などprogrammatic Inertia visitはvisit idを持っていてもsubmit entry自体が作られない残件を評価する。`inertia:before` detailのmethod/urlからunattributed submit entryを補う小さい実装が可能ならprogrammatic overlapping fixtureとともに実装し、initiating component/callbackを特定できない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture redirect protocol fidelity evaluation**: processing fixtureのdev endpointがPOSTに対して直接200 Inertia responseを返し、server validation logic/redirect/sessionをfixture外としている残件を評価する。dev-onlyなin-memory result token付き303 redirectへ変えても小さいなら実装し、real session/cookie/old inputまで再現しない境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture index keyboard/grid evaluation**: fixture galleryのcomponent variant indexにはfilterとdeep linkがあるが、variants gridやarrow key/roving tabindex keyboard navigationがない残件を評価する。native anchor listで十分な操作 semanticsを持つか、grid/composite widget化がaccessibility上の利益を上回るかを判断し、実装しない場合はその根拠と残るvisual density差を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture interrupted outcome evaluation**: fixture galleryのdocument-level action correlationはsuccess/errorをvisit idで追えるが、non-async visit interruptionやcancel/network error/http exceptionはno outcomeのまま残る。`inertia:finish` detailのcancelled/interrupted flagで確実に分かるkindだけ小さいinterrupted-sync fixtureとともに実装し、network error/http exceptionをexact相関できない境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia hidden resync change-kind inference evaluation**: detail pageのhidden foreground resyncはSSE event kindを失い、visible props snapshotの差分だけでは `Issue updated` のgeneric announcementへ落ちる残件を評価する。new commentなど安全に推定できるkindだけをbefore/after snapshot comparatorで復元できるなら小さい実装とし、comment edit/hideや混在変更を区別できない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture automatic action correlation evaluation**: fixture galleryのAction logがcomponent callbackの明示instrumentationへ依存し、overlap submitではsubmit IDを取り違える残件を評価する。document-level Inertia eventのvisit idでsubmit/resultを相関できるなら小さいoverlapping async fixtureとともに実装し、cancel/network errorやprogrammatic visitの境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia full HTML5 named entity evaluation**: markdown rendererのentity parserがamp/lt/gt/quot/apos中心の小さいnamed setだけをdecodeし、goldmarkのfull HTML5 named entity coverageと差がある残件を評価する。battle-testedなentity table dependencyでbundle/test costが小さいなら実装し、残るattribute/parser-order差と採用判断を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture delete endpoint evaluation**: ConfirmDialog fixtureの `/fixtures/delete` がdev-only endpointを持たず、実submitすると404 empty responseによるblankな全画面Inertia error overlayになる。fixture hashを失わない小さいsynthetic responseが可能なら実装し、server redirect/sessionを再現しない境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture action result correlation evaluation**: fixture galleryのAction logがDOM submit開始だけを記録し、Inertia success/error callbackと結果を相関できない残件を評価する。processing fixtureへ明示callback instrumentationを付ける小さい実装が可能なら実装し、single active form前提やcomponent callback自動捕捉でない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture index filter URL persistence evaluation**: fixture galleryのindex filterがhashへ入らずbrowser back/shareで全件表示へ戻る残件を評価する。control hash serializationと衝突しない `#index?q=...` の小さい実装が可能なら実装し、filter stateのURL化による履歴 semanticsを [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture index filter evaluation**: fixture galleryのcomponent variant indexにfilterがない残件を評価する。hash deep linkを壊さずfixture/variant title/descriptionを絞り込める小さい実装が可能なら実装し、variants grid/keyboard navigationなど残るindex差を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture control reset/share serialization evaluation**: fixture galleryのscalar controlにresetとshareable URL serializationがない残件を評価する。hash deep link構造を壊さない小さい実装が可能なら実装し、object/array controlやbrowser history semanticsの限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture typed props generation evaluation**: fixture galleryのprops controlがcomponent props型へ結び付かない残件を評価する。TypeScript type erasure/Vite dev pipeline/manual metadataのcost-benefitを確認し、小さく安全な生成が可能なら実装、不可なら必要なtooling boundaryを [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia hidden tab resync announcement evaluation**: background tabのforeground resyncではissue detailが最新化してもannouncementが出ない差を評価する。visible props snapshotが変わった時だけ `Issue updated.` をannounceし、live status/comment eventのannouncementと重複しない小さい実装が可能なら実装して [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia SSE causation multi-tab evaluation**: status mutation causation tokenがbrowser tab localなecho correlationとして意図どおりか評価する。mutationしたtabだけannouncementを抑制し、同じissueを開いた別tabではexternal updateとしてannounce/reloadされることをproduction実ブラウザで確認し、複数tab semanticsを [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia HTML block unrecognized construct evaluation**: markdown HTML block残件のうち、unterminated comment/script/processing instruction/declaration/CDATAなどparserがnode化しないconstructについてgoldmarkとReact rendererの差をtargeted corpusで評価する。parser情報がある小さいcaseだけ実装し、限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia entity attribute decoding evaluation**: autolink/entity残差分のうち、link destinationとimage alt text内のentity referenceがgoldmarkとReact rendererでどう違うかをtargeted corpusで評価する。小さく安全に埋められる場合だけ代表caseを実装し、parser情報やsanitizer境界による残件を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia SSE causation metadata evaluation**: status mutation dedupの2秒window heuristicを、SSE change eventのactor/session/causation metadataで置き換えられるか評価する。server mutation・zatu CLI・複数tabの意味を壊さない小さい実装が可能なら実装し、無理なら必要なevent/model境界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia HTML block indent parity evaluation**: markdown HTML block残件のうち、4 spaces indent付きHTML開始行についてgoldmarkのblock/code境界とReact rendererの差を評価する。小さく安全に直せる場合だけ代表caseを実装し、parser情報不足による限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia dangerous image DOM parity evaluation**: dangerous image URLがneutralizeされた時、goldmarkの `<img src="" ...>` とReactの `src`なしDOM差を評価する。安全かつ小さい場合だけparityへ寄せ、browser挙動と残る意図差を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia FS-backed Vite deployment evaluation**: single binary復帰に必要なframework upstreamのFS-backed Vite manifest/tag/version resolutionを、go.laravel.com v0.3.0の `vite` / `routing.Assets` / static serving実装から評価する。repo-local adapterを作らずにupstreamへ返すべき設計境界と未解決点を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia status notification deduplication evaluation**: issue close/reopenで自分のmutationによるvisual toastとSSE partial reloadのnon-visual announcementが近接する粗さを評価する。小さく安全な場合だけ自分のstatus mutation echoを抑制し、外部更新のannouncementを殺しすぎない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture page index evaluation**: fixture galleryに残るpage fixture indexの意味をhomemade storybookのpage/variant indexと比較して整理し、実page fixture化と低成本なindex改善のcost/benefitを評価する。小さく有益な範囲だけ実装し、残る限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture typed props control evaluation**: dev-only fixture galleryのfree-form text controlをboolean/select/numberなどのtyped controlへ広げられるか評価する。Storybook props controlsの最小代替として実害がある小さい範囲だけ実装し、型連携やshare serializationがない限界を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia autolink residual parity evaluation**: goldmark inventoryで残るentity decodingとunderscore emphasis内emailのparser-order差について、targeted corpusで実害と修正costを評価する。小さく安全に埋められる差分だけcomponent testとcustom parserへ反映し、残す判断を [inertia-prototype-notes.md](docs/sketch/ja/inertia-prototype-notes.md) / [inertia-rewrite.md](docs/sketch/ja/inertia-rewrite.md) へ記録する。

- [x] **Inertia fixture gallery free-form control evaluation**: markdown renderer fixtureへ汎用text control mechanismとfree-form source variantを追加し、Storybook props controlsの最小代替として役立つか評価する。boolean/select/reset/share serializationやcomponent props型連携がない限界を `docs/sketch/ja/inertia-prototype-notes.md` / `docs/sketch/ja/inertia-rewrite.md` へ記録する。

- [x] **Inertia fixture gallery action logging evaluation**: dev-only fixture galleryにStorybook action loggingの最小代替としてDOM submit/action記録を追加し、processing formとconfirm dialogで役立つか評価する。component callback単位ではない限界を `docs/sketch/ja/inertia-prototype-notes.md` / `docs/sketch/ja/inertia-rewrite.md` へ記録する。

- [x] **Inertia autolink conformance inventory**: goldmark linkify testdataの残件をpass/fail/対象外で整理し、小さく埋められる代表edgeだけcomponent testとcustom parserへ反映する。full conformanceを目標にせず、残差分と判断を `docs/sketch/ja/inertia-prototype-notes.md` / `docs/sketch/ja/inertia-rewrite.md` へ記録する。

- [x] **Inertia message catalog dependency coverage**: `TestInertiaMessageCatalogCoversReactReferences` はpage TSX直下のmessage keyだけを見るため、importされた子component固有keyを落とす近似監査のままである。local importをたどる小さいdependency graph extractionへ強化し、限界を `docs/sketch/ja/inertia-prototype-notes.md` / `docs/sketch/ja/inertia-rewrite.md` へ記録する。

- [x] **Markdown dangerous-link DOM parity**: corpusではdangerous scheme neutralize自体はできているが、goldmarkが空`href`/`src`を残すのに対しclient rendererはlinkをplain text化またはsrcなしimgへ寄せる差が残っている。実際の `@tanstack/markdown` component hook上の出力を確認し、可能なら空URL DOM shapeをgoldmarkへ合わせてcomponent testで固定する。

- [x] **Inertia mutation success toast parity**: classic partial-submitではissue close/reopenとcomment hide/unhide成功時にvisual toastが出るが、React/Inertia redirectではcomment post以外noticeがない。`notice_id` 仕組みを再利用してstatus/hide/unhideのInertia mutationへlocalized flash noticeを載せ、feature testと実ブラウザでvisual toast/announcementを確認する。

- [x] **Inertia comment permalink copy parity**: issue detailのcomment headerにはclassicにあるcopy link buttonがReact側へ未移植。canonical detail URL + `#comment-N` をclipboardへコピーし、copy-tip feedback、hover/focus reveal、localized aria-labelを実装して実ブラウザで確認する。

- [x] **Inertia visual toast parity**: comment投稿成功などのsession flash `notice`は現在non-visual announcementだけ。classic `toast.js` と同じく `popover="manual"` visual toast、named region、Close button、stacking、focus restore、timed dismissal pauseをReact側へ移植し、実ブラウザで日英のvisual/announcement/focus挙動を確認する。

- [x] **Inertia copy markdown feedback parity**: issue detailの `Copy as markdown` はReact化後もfetch+clipboard自体は動くが、classicの `copy-tip` / `role=status` feedbackがなく、fetch後writeなのでuser activationも弱い。Async ClipboardのClipboardItem pathとfallbackを持つcopy helper、success/failure bubble、repeat click/timer cleanupを実装し、実ブラウザでclipboard内容と日英feedbackを確認する。

- [x] **Inertia issue detail SSE delete/a11y parity**: 現在は他人がissueを削除するとpartial reloadが404 HTMLを返し、Inertiaの全画面error modalが出る。classicのようにinline deleted noticeへ留め、 centralized polite live regionを追加してedit/status/new commentのreload成功をannounceする。comment edit/hide/removeの過剰announceは避け、実ブラウザでdelete/edit/new comment/localeを確認する。

- [x] **Markdown alert content wrapper差分の解消**: goldmark-alertはalert bodyを `.markdown-alert` 直下へ出すが、`@tanstack/markdown` は `.markdown-alert-content` wrapperを足す。CSS/semantic役割のないwrapperなのでReact custom rendererではfragment化し、component structure testとvisual referenceで parity差分を1つ減らす。

- [x] **Inertia issue edit version conflict inline化**: issue本体のeditでは `ErrVersionConflict` がInertia visitでもbare 409 error page扱いになり、comment inline editで解決した「SSE live version追従による silent overwrite防止」とUXが揃っていない。Inertia visitではedit pageへredirect-backし、localized `errors.version` とold inputを返し、React form-level errorで表示する。non-Inertiaの409は維持し、feature testと実ブラウザstale-tab編集で確認する。

- [x] **Inertia issue list filter/pagination/share URL検証**: acceptance criterionの「URLは共有/reload可能」をissue listの実操作matrixへ具体化し、GET filter submit、status tab、label/sort、pagination、direct reload/share URL、browser back/forwardで結果とform stateが保たれることを実ブラウザ確認する。bugがあれば修正する。

- [x] **Inertia message key coverage test**: ad hoc auditで見つかった `IssuesFilterAria` 欠落を一度きりの修正にしないため、page TSXが参照する静的/ternary message keyと既知のdynamic Tab keyを抽出し、representative Inertia pagesの `messages` / `pageMessages` に存在することをfeature testで確認する。component dependency graphや任意template keyまで追えない限界を明記する。

- [x] **Inertia issue filter aria message欠落**: `Issues/Index.tsx` が使う `IssuesFilterAria` だけ `pageMessages` へ載っておらず、search formのaria-labelがraw keyへfallbackする。message mapへ追加し、feature testと実ブラウザでaccessible nameを確認する。ad hoc auditの限界も `inertia-prototype-notes.md` へ記録する。

- [x] **Inertia home URLのroot正規化**: frameworkのhome route URLがtrailing slashなしのabsolute rootで生成され、`routepath.Path` が空pathを返すため `appUrls.home` が `""` になりReact layoutのsite titleがcurrent pageを指す。browser-relative root `/` へ正規化し、feature testと実ブラウザで確認する。

- [x] **dev-server fixed port restartのTIME_WAIT false positive**: active SSE接続を残したserver stop後、`tools/dev-server.sh` のport precheckがGo listenerと違い `SO_REUSEADDR` を付けずserver-side TIME_WAITをport使用中と誤検する。precheckをGoのbind semanticsへ寄せ、fixed port restartが即座に通ることを確認する。

- [x] **Inertia asset version mismatchの実ブラウザ評価**: production buildのmanifest versionがdeploy restartで変わった状況を再現し、旧browser pageからのInertia navigationが `409` + `X-Inertia-Location` 経由でfull reload recoveryできるか確認する。rolling deploy中の旧asset保持、manifest cache、server restart要否の運用注意を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia build asset gzip配信の評価**: `/build/assets` のimmutable JS assetを `Accept-Encoding: gzip` へ対応させ、ETag/Vary/304/cache correctnessとpayload削減をfeature testと実サーバで確認する。single binary未解決とは分けて `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia processing fixture harnessの評価**: `fixtures.html` のpending-static限界に対し、Vite dev server専用のdelayed endpointかrouter/form harnessでsubmit→processing→completion/validation errorの動的遷移を再現できるか試す。必要なprotocol response、console error、実用性を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia fixture galleryのstorybook-lite拡張評価**: `fixtures.html` にvariant切替とerror/empty/pendingなどの代表stateを追加し、props controlなしの小さい仕組みでhomemade storybook不足分をどこまで埋められるか評価する。実装コストと残る限界を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia issue comment moderation**: PR #171のissues vertical sliceにcomment edit/hide/unhide/deleteを追加し、既存POST endpointsとlocalized moderation vocabularyをInertia props/formsへつなぐ。version conflictやdelete confirmのReact表現もこのsliceで確認し、残る差分は `docs/sketch/ja/inertia-prototype-notes.md` と `docs/sketch/ja/inertia-rewrite.md` へ記録する。

- [x] **Inertia shared URL propsの衝突解消**: page-level `urls` propがshared `urls`を上書きし、headerのlogin/register/localeリンクが `undefined?...` になる既存defectを直す。shared navigation URLとresource URLのnamespace分離をfeature testで固定し、判断を `docs/sketch/ja/inertia-rewrite.md` / `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia issue delete confirm**: issue詳細のdeleteを `window.confirm` からnative `<dialog>` confirmへ置き換え、cancel focus/backdrop/keyboard挙動と削除後redirectを実ブラウザで確認する。comment deleteで使ったconfirm dialog patternを共通化できるか判断し、結果を `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia deployment/embed設計評価**: `npm run build` 由来の `public/build`、explicit `/build` route、classic `public/static`、embed FS/単一binaryとの関係を調べ、production deploy手順とupstream/embed化選択肢を `inertia-rewrite.md` / `inertia-prototype-notes.md` へ記録する。必要なら最小のbuild/testで単一binary可否を確認する。

- [x] **Inertia最終比較結論**: acceptance 9として、classic SSR / Laravel SSR / Inertia CSR / SPAの実装量・UI応答・test容易性・JS必須化・deployment差分を整理し、prototypeの採用/非採用判断と残る移行候補を `docs/sketch/ja/inertia-rewrite.md` と `docs/ja/decisions.md` へ記録する。

- [x] **Inertia CSRF mismatch UX**: 有効期限切れ/不一致tokenでのPOSTがbuilt-in 403 modalになる経路を確認し、Inertia visitだけredirect-back + flash statusへ変換する。non-Inertia callerの403を変えないこと、localized notice、feature test、実ブラウザ表示を確認し、判断を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。


- [x] **Inertia Vite dev server/HMR経路の評価**: production build以外に `npm run dev` / framework vite dev integrationでInertia prototypeを起動できるか確認し、HMR/react refresh、CSP、asset URL、Go server側の必要環境変数を整理する。実現に必要な最小設定だけを行い、判断と運用上の罠を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。


- [x] **Inertia React component検証loopの評価**: homemade storybookを代替する最小のcomponent-first検証として、go-spa版のvitest browser-mode patternを1コンポーネントへ適用できるか試す。依存追加の重さ、Vite Plusとの共存、実行速度、Inertia mockの必要範囲を評価し、判断を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。




- [x] **Inertia interactive fixture galleryの評価**: Vite dev server専用のdev-only fixture pageを追加し、React componentをapp DB/serverなしでHMR付きに表示できるか試す。Inertia context依存、CSS配線、production bundle非含有、fixed visual referenceとの使い分けを `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia visual fixture検証loopの評価**: vitest browser-modeの `toMatchScreenshot` でConfirmDialogとMarkdown rendererのvisual referenceを最小導入し、baseline更新手順、CSS適用、flake耐性、homemade storybook代替としての限界を `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia markdown残差分の縮小**: `www.`/email autolink、alert icon、raw HTML omissionのうち拡張で小さく埋められるものを `@tanstack/markdown` extension/componentへ実装し、component browser testとgoldmark corpus比較で確認する。残る intentional divergenceを `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia middleware scopeとfeature test拡充**: Inertia middlewareをReact page/mutation経路へ限定し、fragment/SSE/markdown等のclassic endpointへ共有props/asset-version/error-page変換を適用しない構成へ整理する。`ReloadOnly` を使うpartial reload testとvalidation/error bag testを追加し、判断を `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia workspace pages**: workspaces index/new/deleteを `inertia.Render` 化し、既存POST validation/delete semanticsを再利用する。slug validation、作成成功、last workspace delete拒否、delete confirm/cancel戻りをfeature testと実ブラウザで確認し、判断を `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia auth pages**: login/register GETを `inertia.Render` 化し、既存POST/validation/session authを再利用する。next redirect、old input、localized error、auth切替リンクをfeature testと実ブラウザで確認し、判断を `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia hidden tab/SSE state保持**: issue詳細でhidden tabにした間のSSE disconnect/resyncと、partial reload中の `<details>` open state・comment draft保持を実ブラウザで確認する。欠陥があれば最小修正し、判断を `docs/sketch/ja/inertia-rewrite.md` / `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia markdown editor/preview**: issue create/editとcomment formのtextareaへMarkdown editor/previewを統合し、表示本体と同じclient rendererでlocal previewする。draft restore、Ctrl+Enter、error表示、SSE partial reload中のstate保持を確認し、markdown corpus parityの不足分を `docs/sketch/ja/inertia-prototype-notes.md` へ記録する。

- [x] **Inertia CSR prototype**: `docs/sketch/ja/inertia-rewrite.md` のCSR-only方針を、startup flagで切り替えられる実験prototypeとして検証する。目的はproduction同等の全面移行ではなく、server-driven props/forms/partial reloadとclient markdownの実際の摩擦を測ること。
  - [x] **frontend build/bootstrap**: Vite + React + Inertiaの最小build配線、`resources/views/app.html`、`resources/js/app.tsx`、typecheck/build commandを追加する。
  - [x] **shared props/layout**: auth user、locale、共通URL、flash/error propsをInertia middlewareへ載せ、React layoutでnavigation/headerを表示する。
  - [x] **issues read vertical slice**: issue一覧（filter/pagination/labels）と詳細（body/comments/meta）を`inertia.Render`へ移し、server生成URL propsで画面遷移する。
  - [x] **issues mutation vertical slice**: issue作成/編集/status更新/comment投稿をInertia form POSTへつなぎ、validation redirect-backとPRG redirectを確認する。
  - [x] **client markdown prototype**: `@tanstack/markdown`でissue/comment bodyを描画し、`#N` issue referenceとhard wrap extensionのparityを確認する。
  - [x] **SSE invalidation prototype**: 既存SSE endpointを残し、fragment fetchではなくInertia partial reload/reloadでlist/detailを更新する。
  - [x] **prototype evaluation**: 実装中に判明したずれを`docs/sketch/ja/inertia-rewrite.md`へ反映し、次に進む範囲とやめどきを記録する。

- [x] **seed sibling batch ownership**: demo seedingで同一parent配下のhomogeneous child rows（issue comments、discussion threads/replies）を `CreateManyRelated` へ寄せ、cross-table insert groupingとfixture timestamp/ID contractの境界をdecisions/sketchへ記録する。
- [x] **id oldest ordering vocabulary**: production queryでid昇順が「最も古いrowを選ぶ」意味を持つseed workspace fallbackとlabel duplicate tiebreakを `Oldest("id")` へ寄せ、単なるdeterministic/test orderingとの境界をdecisions/sketchへ記録する。
- [x] **label workspace visibility ownership**: `LabelVisibleInWorkspace` のworkspace-owned側equalityを `OrWhereBelongsTo` へ寄せ、shared NULL predicateだけはrelationship外条件として残す境界をdecisions/sketchへ記録する。
- [x] **api token ownership create**: API token発行で手書きしている `user_id` を `User.APITokens` relationship + `CreateRelated` へ寄せ、hash primary keyとuser existence contractの分担をdecisions/sketchへ記録する。
- [x] **single-condition related filter shorthand**: issue listのlabel id filterを `WhereHas` callbackから `WhereRelationEq` へ寄せ、multi-condition/scopeを持つlabel/author searchはcallbackへ残す境界をdecisions/sketchへ記録する。
- [x] **discussion category create association**: discussion create/seedでvalidationやlookupにload済みのcategory modelから `Associate` でbelongs_to keyを設定し、optimistic update/query valuesには残す境界をdecisions/sketchへ記録する。
- [x] **seed graph relationship ownership**: demo seedingのissue/discussion/thread/reply作成で手書きしているparent foreign keyを `CreateRelated` へ寄せ、categoryのようなindependent reference keyはbuilder valuesのまま残す境界をdecisions/sketchへ記録する。
- [x] **seed category batch create**: master/demo seedingの独立した固定discussion category rowsを `model.CreateMany` へ寄せ、lookup-or-create labelsやparent-linked fixture rowsへ広げない境界をdecisions/sketchへ記録する。
- [x] **discussion reply parent predicate relationship ownership**: discussion reply write chainのthread→discussion確認で手書きしている `discussion_id` equalityを `WhereBelongsTo` へ寄せ、relationship metadataとnested write scopeの分担をdecisions/sketchへ記録する。
- [x] **parent activity bump model write**: issue/discussion/pull comment作成やanswer移動で既にload済みのparent rowをbuilder id updateではなく `model.Update` でtouchし、conditional/atomic writeとの分担をdecisions/sketchへ記録する。
- [x] **label workspace visibility model scope**: shared-or-own workspace label条件の重複を `models.Label` のparameterized scopeへ集約し、label picker/route lookup/search filter/link replacementから `.Scope` で使う。visibility semanticsとarchived/kind条件の分担をdecisions/sketchへ記録する。
- [x] **template machine datetime formatting**: production viewsの `<time datetime>` 生成をGo method直呼びからLaravel viewの `date` functionへ寄せ、human表示のlocalized `fmtTime` との分担をdecisions/sketchへ記録する。見た目とwire文字列は変えず、template変更なので `make test-storybook` を実行する。
- [x] **scoped label uniqueness validation**: label create/updateのactive duplicate preflightをscope/kindを考慮した `model.Unique` へ寄せる。create時のarchived restore例外とupdate時のimmutable kind/scope、race-safeなaction sentinel errorの分担をdecisions/pitfallsへ記録する。
- [x] **declarative database validation rules**: register username uniquenessとdiscussion category existenceを `model.Unique` / `model.Exists` へ寄せ、race-safeなaction側sentinel errorとの分担をdecisionsへ記録する。quiet filteringが必要なlabel idには適用しない。
- [x] **form input typed binding boundary**: issue/discussion formの `label_id[]` quiet filteringとdiscussion replyの `thread_id` parsingがLaravel Go binder/validationへ移せるか検証する。移せる部分だけ型付きbindingへ寄せ、invalid静默dropやtextarea error付け替えなどproduction wire semanticsに必要なadapterはdecisions/pitfallsへ明記する。候補は `docs/sketch/ja/laravel-go-rearchitecture.md` のframework binding移行ログの続き。
- [x] **API/CLI compatibility package boundary narrowing**: `/api/v1` machine compatibilityをproduction implementation、frozen wire contract、classic store adapter、future `routes/api.go` ownershipへ分ける。現状の依存分類は `docs/ja/decisions.md` の「API/CLI compatibility package boundary」参照。
  - [x] **JSON wire DTO ownership の分離**: API server implementationからwire response DTOを `internal/apiwire` 相当へ分け、`internal/client`/`zatu` outputがserver package経由でclassic storeへ依存しないようにする。
  - [x] **legacy contract type owner の抽出**: legacy entity/input/filter/error/validation vocabularyを `internal/legacycontract` へfrozen compatibility contractとして移し、`internal/store` 側はclassic implementation向けalias/delegateへ縮める。resourceごとにAPI/client/CLI boundaryの参照をowner packageへ切り替える。
    - [x] **workspace contract vocabulary の抽出**: Workspace/WorkspaceInput、workspace validation、FieldError共通基盤、duplicate/last-workspace errorを `internal/legacycontract` へ移し、API/client/CLIのworkspace boundaryをowner package参照へ切り替える。
    - [x] **issue/comment contract vocabulary の抽出**: Issue/Comment/ input/patch/list filter/status/search constantsとissue/comment validation、関連sentinel errorをowner packageへ移す。
    - [x] **label contract vocabulary の抽出**: Label/LabelInput/kind constants/label validation/duplicate errorをowner packageへ移す。
    - [x] **discussion contract vocabulary の抽出**: Discussion/Category/Thread/Comment/input/filter/format constants/validation/discussion sentinel errorsをowner packageへ移す。
    - [x] **pull contract vocabulary の抽出**: PullRequest/PRComment/input/filter/merge metadata/status constants/validation/pull sentinel errorsをowner packageへ移す。
    - [x] **shared account/moderation/error vocabulary の抽出**: User/APIToken/Moderation、ErrNotFound/ErrVersionConflictなどcross-resource sentinel errorをowner packageへ移す。
  - [x] **production API implementation と classic store adapter の分離**: `internal/api` に混在する `NewLaravel` production read/write adapterと `NewClassic` legacy store backendをpackage boundaryへ分け、bootstrapがmachine compatibility以外のclassic persistenceへpackage-levelで到達しない形を検討する。
    - [x] **workspace production adapter の抽出**: workspace read/writeを `internal/laravelapi` へ移し、handlerのworkspace分岐をnarrow backend呼び出しへ置き換える。
    - [x] **issue/comment production adapter の抽出**: issue/comment read/writeを `internal/laravelapi` へ移し、handlerのissue/comment分岐をnarrow backend呼び出しへ置き換える。
    - [x] **label production adapter の抽出**: label read/writeを `internal/laravelapi` へ移し、handlerのlabel分岐をnarrow backend呼び出しへ置き換える。
    - [x] **discussion production adapter の抽出**: discussion/thread/reply read/writeを `internal/laravelapi` へ移し、handlerのdiscussion分岐をnarrow backend呼び出しへ置き換える。
    - [x] **pull production adapter の抽出**: pull/comment/merge read/writeを `internal/laravelapi` へ移し、handlerのpull分岐とgit pin/merge orchestration ownerを整理する。
    - [x] **bearer token production adapter の抽出**: API token lookupのproduction/classic分岐をbackend boundaryへ移し、`internal/api` からdatabase直接参照を外せるか判断する。
  - [x] **`routes/api.go` ownership の再判断**: Laravel kernel上のAPI route化がCSRF/bearer auth/405/JSON error/body non-parse contractと両立するかをversion-matched docsで確認し、移すものとstdlib compatibility adapterに残すものを分ける。

- [x] **workspace-less compatibility redirect の stateless handler 化**: `handlers/compatibility` のfallback保持struct/constructorを除き、stdlib redirect handlerをpackage-level factoryとして組み立て、`routes.Web` のtransitional compat dependencyを削る。

- [x] **pull route registration の static wiring 化**: repo有無によるroutes conditional registrationをやめ、pull feature availabilityをmiddleware/service側でfail-closedに判定し、`routes.Web` とview funcsのstartup boolean配線を削る。

- [x] **large resource handler の transitional dependencies 除去**: issues/discussions/pullsに残るrequestごとのprivate struct assemblingを除き、upstream Laravel Goらしいpackage-level action + `services.From` の形へ寄せる。
  - [x] **issues handler dependencies の除去**: `handlers/issues` の `dependencies`/`handlersFrom` を除き、hub利用をevent endpoint内の `services.From` へ閉じ込める。
  - [x] **discussions handler dependencies の除去**: `handlers/discussions` の同種のtransitional shapeをissuesと同じ方針で除去する。
  - [x] **pulls handler dependencies の除去**: `handlers/pulls` の同種のtransitional shapeをissuesと同じ方針で除去する。

- [x] **production legacy type dependency narrowing**: production handler/support/bootstrap から `internal/store` への残存依存を、type ownerごとにproduction support/model/actionsかexternal compatibility contractへ分ける。inventoryと分類は `docs/ja/decisions.md` の「production legacy type dependency」参照。
  - [x] **legacy export wrapper の boundary 分離**: production markdown export本体はmodel projection専用に保ち、store-shaped classic/API/CLI wrapperとconversionを `internal/legacyconv` 側へ移して `internal/export -> internal/store` を切る。
  - [x] **production i18n/message catalog ownership化**: locale catalog、message/field label、dynamic template funcs、JS dictionary、locale resolution/cookieの正をproduction supportへ移し、legacy `internal/web` はclassic wrapperとして使う。
  - [x] **production markdown/form/auth/security helper ownership化**: markdown renderer、form body limit、auth validation/delay/next URL helper、security headersのproduction entry pointをsupport/bootstrap側へ移し、production handlerがhelper目的で `internal/web` をimportしないようにする。
  - [x] **styled fallback の narrow production adapter化**: styled 404 fallbackがclassic `internal/web` handlerと `store.User` shapeを必要としない形へ縮小し、bootstrap/compatibilityからlegacy store型への依存を外す。
  - [x] **storybook fixture の production model ownership化**: Laravel storybook fixtureが便利さのためにlegacy store DTOを使わず、model/fixture専用shapeまたはfactoryへ寄せる。
- [x] **production bootstrap dependency surface narrowing**: upstream `bootstrap.Options()` / `services.New` の形に近づけ、zatudan固有のstartup contractだけをcmd/bootstrap境界へ残す。分類と移動可否は `docs/ja/decisions.md` の「production bootstrap dependency surface」を参照。
  - [x] **logger injection の撤去**: production constructorから `Logger` / `NewWithLogger` を外し、storybookのsilent loggingはstorybook専用constructor内部へ寄せる。
  - [x] **database dependency shape の統合**: `DatabaseURL` と `*db.DB` の重複注入を `bootstrap.Database` へまとめ、app.CloseがDB poolをcloseするownershipを明示する。
  - [x] **storybook BasePath の内部化**: disk-backed view reloadに必要なrepository root推定をcaller側ではなくstorybook bootstrap側へ寄せ、production startup contractにBasePathを出さない。
  - [x] **production legacy/API/static adapter composition の内部化**: styled 404 fallback、`/api/v1` compatibility、`/static` mountをcmdが個別に組み立てるのではなくbootstrapのproduction compositionへ寄せる。api token/repo/databaseだけをstartup contractとして渡す。
  - [x] **pull repository interface の API/browser 統合**: JSON compatibility APIとbrowser serviceが同じ `gitrepo.PullOperations` を受け取れるようにし、`NewServer` でconcrete repoをbridgeする必要をなくす。
  - [x] **bootstrap.Options shape の upstream 化**: static wiringとstartup overrideを分け、`Options` がmigration用の大きな `Dependencies` structを必要としない形へ近づける。
- [x] **pull git repo interface ownership の整理**: pull workflowが必要とするgit操作interfaceを `services` packageからintegration owner側へ移し、`services/services.go` をupstream推奨のthin wiringへ寄せる。construction自体はCLI startup contract上cmd/bootstrap境界に残す。
- [x] **production service/bootstrap ownership の整理**: upstream `services.New`/`services.From` patternに合わせ、SSE invalidation hubはservicesが構築するshared serviceへ寄せる。pull git repoはCLI flag/database path依存のoptional startup resolutionをservices.Newへ移せるかを判断し、bootstrap/services/cmdの注入境界をdecisionsへ記録する。
- [x] **production handler/support 内の残存 store import の boundary cleanup**: label kind constantsは `models.LabelKind*`、author legacy conversionは `internal/legacyconv` を使い、production handler/supportからdirectな `internal/store` 依存をcompatibility bridgeへ限定する。
- [x] **validation limits/moderation reasons の production ownership化**: browser/action側が参照するlength limitsとhide reasonsをlegacy `store` からproduction support packageへ移し、classic/API/CLIだけlegacy validation implementationを保持する。
- [x] **pull comment input/merge metadata の production ownership化**: `store.PRCommentInput`/`store.PRMergeInfo`/`MergeGitTimeout` をproduction ownerへ移し、API/CLI boundaryだけlegacy DTOへ変換する。
- [x] **pull input/filter/status constants の production ownership化**: `store.PRInput`/`store.PRListFilter` をproduction ownerへ移し、API/CLI boundaryだけlegacy DTOへ変換する。pull status constantsは `models.PullStatus*` 側を正にする。
- [x] **pull entity projection の production model 化**: pull list/detail/conversation/file comment readをlegacy `store.PullRequest`/`store.PRComment`から `models.PullRequest`/`models.PullComment`へ寄せ、git diff helper・API/CLI・pull markdown exportのboundary conversionを明示する。
- [x] **issue/discussion input/filter/patch/status constants の production ownership化**: `store.IssueInput`/`IssuePatch`/`ListFilter`/`DiscussionInput`/`DiscussionListFilter` と status/format/search constantsをproduction ownerへ移し、API/CLI boundaryだけlegacy DTOへ変換する。
- [x] **markdown export の production model 化**: browser markdown endpointはlegacy DTO conversionを経由せず `models` projectionをrenderし、classic/API/CLIは明示的なlegacy wrapperを使う。
- [x] **Discussion entity projection の production model 化**: discussion list/detail/thread/reply readはlegacy DTOではなく `models.Discussion` graphを使い、API/CLI/markdown export boundaryだけ変換する。
- [x] **Issue entity projection の production model 化**: issue list/detail/comment readはlegacy `store.Issue`/`store.Comment`ではなく `models.Issue`/`models.Comment` を使い、markdown export/API/CLIなどlegacy wire boundaryだけ変換する。
- [x] **user/API token の production model 化**: layout/error pageとtoken administrationのproduction readはlegacy `store.User`/`store.APIToken` projectionではなく `models.User` ベースを使い、API/CLI compatibility boundaryだけlegacy DTOへ変換する。
- [x] **label model の production 直利用**: label management/resource form pickerはlegacy `store.Label` ではなく `models.Label` を使い、shared scopeのnil workspaceをproduction template/validationで扱う。API/CLI compatibilityだけlegacy DTO変換に留め、label inputはactions所有へ寄せる。
- [x] **workspace model の production 直利用**: layout/nav/browser handlersはlegacy `store.Workspace` DTOではなく `models.Workspace` を使い、count aggregateはmodel methodでtemplate互換にする。API compatibilityだけwire DTO変換に留め、workspace inputもactions所有へ寄せる。
- [x] **production domain sentinel error の actions 所有化**: version conflict、duplicate、moderation、pull transition/anchor/pinなどのsentinel errorをproduction actions側へ複製し、handlers/supportはactions errorを見る。`/api/v1` compatibilityだけはlegacy store sentinelとのdual mappingに留める。
- [x] **production not-found error の Laravel 自然化**: production actions/support/handlers は legacy `store.ErrNotFound` ではなく `sql.ErrNoRows` を返し、API compatibilityだけはclassic store errorと両方を受けるadapterに留める。これを足場にdomain sentinel errorを段階的にlegacy storeから切り離す。
- [x] **production bootstrap/legacy fallback の store 非依存化**: `bootstrap.OpenDatabase` と `cmd/zatudan` が legacy `Store` を組み立てない形へ寄せる。styled 404 fallback は Laravel auth user を使い、legacy session lookupをproductionで行わない。DB inspect/analyzeはstore methodではなくroot側のmaintenance actionから呼ぶ。
- [x] **production API composition の store 非依存化**: `/api/v1` compatibility本体は `internal/api` に残すが、production mountは `api.NewLaravel` でlegacy storeをconstructorへ渡さない。classic standalone向けのstore fallbackは `api.NewClassic` へ明示的に分け、未使用になった `web.WithDatabase` bridgeとlegacy-store spyを撤去する。
- [x] **database factories/testing fixture の自然化**: upstream Laravel Go skeleton にある `database/factories/` を追加し、User/Workspace/Issue/Discussion/PullRequest と post/reply graph を framework factory で作れるようにした。seeder testでの利用を開始し、今後の新規Laravel側testでは生SQLやlegacy store fixtureよりfactoryを優先する。
- [x] **Laravel Go らしいリアーキテクチャ**: PR #158 で導入済みの strangler migration を土台に、Laravel Go で最初から書いた場合に近い skeleton layout / resource handler / services/actions 構成へ寄せる。固定軸は古典的 SSR とモダンブラウザ機能の利用で、Inertia/React 化は目的にしない。計画の正は `docs/sketch/ja/laravel-go-rearchitecture.md`。
  - [x] **リアーキテクチャ計画の記録**: upstream `laravel/go` v0.3.0 skeleton、同梱 skills、version-matched framework docs を再確認し、現行構成との差分・再検討する decisions・段階計画を `docs/sketch/ja/laravel-go-rearchitecture.md` と `docs/ja/decisions.md` に記録する。
  - [x] **bootstrap/routes/resources layout 分離**: `internal/laravelapp/app.go` の route table や app wiring を `bootstrap/`、`routes/`、root `resources/` へ behavior unchanged で移し、storybook/test の constructor も追従する。
  - [x] **小さい resource handler package 化**: workspaces/auth/shell/preview/labels を `handlers/<resource>/` へ移し、handler struct 中心の monolith から package-level CRUD action 中心の構成へ寄せる。
  - [x] **issues/discussions/pulls handler package化**: 大きい resource を `handlers/issues`、`handlers/discussions`、`handlers/pulls` へ分割し、custom verb 相当は sub-resource の意味で整理する。shared form/fragment helper の owner を決める。
  - [x] **services/actions の導入**: store/repo/hub を `services.From` 経由に寄せ、comment mutation、moderation、pull merge/status/repair-pin などの multi-step operation を `actions/` へ切り出す。cmd/zatudan 起動処理との責務も見直す。
  - [x] **legacy browser fallback の解体**: browser HTML の残存 ownership を inventory し、workspaceless compatibility redirect、JSON API composition、static assetsのresources/bootstrap分離は済み。production fallbackはstyled 404だけのnarrow adapterとし、classic renderer/template/storyはproduction所有物ではなくcomparison corpusとして残す判断を記録する。
  - [x] **persistence/auth の再設計**: production persistence/authをLaravel model/action/session/seeder/query-builder境界へ移す。password hashのlogin-time bcrypt migration、remember-me、legacy session upgrade bridge撤去、browser/API/CLIの主要read/write統一、master/demo data seeding、change watcher action化、production schema bootstrapのLaravel migration baseline化、legacy sessions tableのproduction drop、legacy schema chainのroot `database/legacyschema`移動まで済み。他resourceのoptimistic concurrency/transaction ownership/changes atomic writeもinventory済み。
  - [x] **API/test/storybook の整理**: `/api/v1` compatibility は `internal/api` ownerのまま Laravel API routesへ移さず、production mountはbootstrap infrastructureへ分離する。大型 `app_test.go` は resource feature test へ分割済みで、services.Store union削除、storybook fixtureStore narrowing、compiled host boundaryとminigo/x/storybook gapsのinventoryも済み。
- [x] **Laravel Go 移植実験**: `docs/sketch/ja/laravel-go.md` の strangler fig 方針に沿って、Laravel front controller と fallback を動かし、小さい resource から段階移植する。完全移行ではなく実験的な vertical slice の検証から始める。
  - [x] **一次情報調査**: 公式 skeleton、pkg.go.dev、version-matched docs を `docs/sketch/ja/laravel-go.md` に整理する。
  - [x] **workspace vertical slice**: `/workspaces` 一覧・作成・削除確認/削除を Laravel handler + view に移し、それ以外の route を legacy fallback で維持する。
  - [x] **workspace slice の parity 回収**: Laravel view 側の i18n、language switcher、pulls navigation、static cache busting、login/register の next URL など、legacy layout とずれている部分を埋める。
  - [x] **workspace live-update slice**: Laravel view の storybook coverage、`Response.Fragment` による workspace list partial、`web.StreamEvents` による SSE invalidation を小さい vertical slice で検証する。
  - [x] **labels 管理の Laravel 移行**: list/create/edit/update/archive/restore を legacy URL のまま移し、storybook coverage を追加する。
  - [x] **storybook lane 統合**: legacy app corpus と Laravel corpus を1つの index で見られるようにする。minigo `x/storybook.Library` を consumer 側へ接続し、Laravel view の UI-only 編集が restart なしで反映されることも確認した。
  - [x] **storybook fixture の live endpoint noise 整理**: unified library では Laravel fixture page の SSE URL が classic-only fallback へ向かい、browser console に 404 noise が出ていた。non-conflicting list endpoint と Laravel fixture ID の detail endpoint だけを `laravelstory.ServeLiveFixture` 経由で Laravel fixture app へ proxy し、console noise を消す。
  - [x] **auth login/logout slice**: auth/session ownership を legacy store に残す方針を決め、`/login` GET/POST と `/logout` POST を Laravel route/view へ移し、safe next、shared session cookie、validation redirect-back/old input、legacy layout でも失効できる tokenless logout contract を検証する。
  - [x] **auth register slice**: `/register` GET/POST を Laravel route/view へ移し、name trim、100文字上限、password 8–256文字、duplicate name、即時 login session、safe next を legacy contract と比較しながら検証する。
  - [x] **issues list/delete/live update slice**: 小さい方の issues list を Laravel へ移し、filters/pagination/delete confirmation/delete POST/fragment/SSE invalidation を legacy contract と比較しながら検証する。
  - [x] **discussions list/delete/live update slice**: issues list と対称に discussions list を Laravel へ移し、category/answered/q/sort filters、pagination、delete confirmation/delete POST、fragment/SSE invalidation、list-visible mutation の change topic を検証する。
  - [x] **form-driven partial POST の移行設計**: `X-Partial` POST、Laravel validation の `InputError`/`WithErrors`/422 fragment、redirect-back/old-input contract の対応を決める。
  - [x] **discussion create slice**: 小さい write slice として discussion create form/POST を Laravel へ移し、category/label validation、redirect-back/old input、draft cleanup cookie、成功後の legacy detail 遷移を検証する。
  - [x] **form partial helper + discussion edit slice**: form-driven partial POST を shared helper 化し、discussion create/edit に適用する。detail/thread/edit を比較し、最小境界の edit を移行して validation、redirect-back/old input、draft cleanup、CSRF、version conflict、live update topic を検証した。
  - [x] **issue edit slice**: discussion detail/thread/comment と小さい form を比較し、最小境界の issue edit form/POST を Laravel へ移す。validation、redirect-back/old input、markdown editor/draft cleanup、CSRF、version conflict、live update topic を検証した。
  - [x] **次 resource の移行判断**: discussion detail/thread/comment と issue create/status を比較し、legacy renderer との境界が最小の issue create を選ぶ。status POST は form markup が legacy detail renderer に埋め込まれ、Laravel CSRF token bridge が必要なため後回しにした。
  - [x] **issue create slice**: issue create form/POST を Laravel へ移し、validation、redirect-back/old input、current-request-only partial old input、markdown editor/draft cleanup、CSRF、legacy session author、live update topic、実ブラウザ遷移を検証した。
  - [x] **次 write slice の移行判断**: issue status、issue detail/comment、discussion detail/thread/comment を比較し、CSRF token を無理に bridge しない coherent な最小境界として issue detail/comment を選ぶ。status は article fragment を共有するため同じ slice で移す。
  - [x] **issue detail/comment slice**: issue detail、comment create、status POST、article/comments fragments を Laravel へ移し、validation、redirect-back/old input、current-request-only partial old input、CSRF、legacy session author、live update topic、fragment response を検証する。
  - [x] **issue detail remaining write slice**: comment edit/delete/hide/unhide、markdown export、detail SSE の所有境界を決めて移した。comment moderation は legacy partial fragment と moderation form の整合を検証した。
  - [x] **markdown preview slice**: `/preview` と `/w/{workspace}/preview` の所有境界を決めて移した。stateless endpoint として CSRF/session を外しつつ、legacy cross-origin protection・body limit・workspace linkify・markdown whitespace を保つことを検証した。
  - [x] **discussion detail/thread/reply slice**: detail renderer、thread/reply composer、answer mark、edit/delete/hide/unhide、threads/replies/article fragments、detail SSE、markdown export を Laravel へ移す。nested lookup、fragment response、reply draft restore、live update topic を検証する。
  - [x] **legacy compatibility route の整理**: `/issues`、`/discussions` など workspaceless redirect/compat route を Laravel へ移すか legacy fallback に残すか決める。
  - [x] **go.laravel.com v0.3.0 追従判断**: skeleton clone は v0.3.0 を使い、CSRF mismatch が 419 から 403 + `X-CSRF-Error` へ変わっている。pulls slice へ入る前に upgrade するか v0.2.0 pin を続けるか決める。
  - [x] **pulls browser slice の分割判断**: git-backed PR list/detail/create/edit/files/comments/status/repair-pin/merge/events/fragments を vertical slice に分解し、gitrepo ownership と SSE/fragment/comment moderation の境界を決める。
  - [x] **pulls browser slice の移行**: 分割判断に従って pulls routes を Laravel へ移し、git-backed merge/status/comment contract、CSRF、live update、partial response を検証する。
    - [x] **pulls metadata shell slice**: `/pulls` list、`/pulls/new` + create、`/pulls/{id}/edit` + update を移し、repo injection、ref normalization、create pin、CSRF、validation、pagination/filter、version conflict を検証する。
    - [x] **pulls detail live/moderation slice**: detail、article/comments fragments、detail SSE、comment edit/delete/hide/unhide を移す。comment create POST は files page 側 form も同じ endpoint を使うため次 slice に残す。
    - [x] **pulls files/comment creation slice**: files changed page と `/pulls/{id}/comments` POST を一緒に移し、diff rendering、rename/left-side anchor、snippet snapshot、partial append、CSRF を検証する。
    - [x] **pulls git mutation slice**: status close/reopen、repair-pin、merge confirmation/POST を移し、pin、merge reservation、conflict/dirty/concurrent update、timeout、PRG/fragment contract を検証する。
    - [x] **pulls legacy browser cleanup**: legacy HTML pulls handlers/routes/templates/renderers の dead code を外し、API/CLI ownership を変えずに browser route の最終 parity を確認する。
  - [x] **残存 shell/static/API 境界の判断**: home、locale endpoint、static assets、JSON API、404 fallback を Laravel へ移す対象とするか、legacy ownership のまま残すかを docs に決める。
  - [x] **shell home/locale slice**: root redirect と `/locale` endpoint を Laravel へ移し、default workspace fallback、Referer sanitization、lang cookie、legacy direct/test contract を検証する。
  - [x] **Laravel error page parity slice**: migrated Laravel routes の 404/409/422/500 が framework generic page になっている差分を洗い出し、legacy styled error page 相当を Laravel view/custom error rendering で再現するか決めて実装する。
  - [x] **Laravel ORM/model 移行判断**: 既存 `internal/store` の system of record を維持するか、Unix timestamp schema conversion を含めて Laravel ORM へ移すかを実験結果から判断する。
- [x] **go.laravel.com v0.7.0 upgrade**: PR #158 の Laravel browser slice で `go.laravel.com` を v0.3.0 から最新 v0.7.0 へ上げ、version-matched upgrade guide の必須変更を適用した。nested module `cmd/storybook` の依存整理と実サーバー確認も含める。
- [ ] **Laravel app package の declscope 境界整理**: `internal/laravelapp` は strangler 用の flat package のままで、route composition・resource handler・test helper が production/test boundary を跨いでいる。PR #166 の構成再編に合わせて legacy web/api/cli と同じ route registration / shared seam の形へ整理し、`make check-declscope` を通す。
- [x] **minigo storybook 更新追従**: 最新の `x/storybook`（fixture generation 等）で全 story / app mount / export が動くことを確認し、古い制限由来の迂回実装や手順を素直な使い方へ整理する。見つかった upstream 側の不足は minigo issue へ返す。

- [x] **bootstrap constructor surface の narrowing**: upstream skeleton の no-argument `bootstrap.Options()` に近づけつつ、zatudan 固有の startup contract だけを production composition 境界へ残す。現行 inventory と残差は `docs/ja/decisions.md` の「bootstrap constructor surface」参照。
  - [x] **production/test constructor boundary の分離**: production runtime dependency struct から fallback handler injection を外し、genericな `New`/`NewWithDatabase` を test/comparison 用であることを明示する constructor 名へ分ける。
  - [x] **`cmd/zatudan init` の migration ownership 分離**: init が comparison constructor を migration side effect のためだけに組み立てない形へ寄せ、app key/migration/close ownership を明示する。
  - [x] **no-argument `bootstrap.Options` の残差判断**: static assets、API adapter、pull repo startup resolution、comparison fallbackのどれが upstream shape に乗らないかを分類し、乗る部分だけ `Options` へ移す。
  - [x] **storybook constructor surface の narrowing**: storybook fixture専用constructorから未使用のcaller-supplied fallback引数を外し、comparison constructorとの公開面を分ける。
  - [x] **static `bootstrap.Options` baseline の公開**: upstream shapeのno-argument Optionsをstatic wiring boundaryとして用意し、production startup inputsとの重複/残差を明示する。
  - [x] **zatudan config customization の `Configure` hook 化**: prebuilt Configをやめ、laraveltest/env overrideが効くupstream shapeへ寄せる。
  - [x] **Laravel seeder registration と laraveltest smoke harness**: seedersをupstream shapeでOptionsへ登録し、RefreshDatabase/SeedOnceを使う最小feature test経路を作る。

- [x] **laraveltest harness 移行**: upstream skeletonの `tests.New` 経路を使い、custom httptest/bootstrap harnessをcanonical production routeのtestから順に置き換える。comparison fallback、trailing slash、API adapter、repo-dependent pullsなどproduction `Options` に乗らない境界は無理に移さない。
  - [x] **read-only workspace fragment test の移行**: `/workspaces` とfragment/live wiring assertionsを `tests.New` + webtest assertionsへ寄せる。
  - [x] **form/CSRF/auth feature test の移行境界 inventory**: redirect-back validation、cookie locale、login/registerのどれが `laraveltest` へ素直に乗るかを小さく分類し、乗るものだけ移す。
  - [x] **login/register form flow の laraveltest 移行**: factory userとwebtest redirect/cookie assertionsで、restart/persistent DBやlegacy cookie境界を除く認証form testを小さく移す。
  - [x] **logout/session cookie flow の laraveltest 移行判断**: tokenless same-origin logout、database session table、remember cookieのどこまでがin-memory harnessで検証できるかを分け、移せるものだけ移す。
  - [x] **login/register成功時のsession cookie flow の laraveltest 移行判断**: `WithoutRedirects` response cookieとshared jarで即時login・cookie attributeを検証できるかを確認し、restart/rememberを除いて移す。
  - [x] **register validation contract の laraveltest 移行**: table-driven validation redirect-backをfactory userと `AssertRedirectBackWithErrors` へ寄せ、password非flashとsanitized nextを保つ。
  - [x] **label create validation/duplicate の laraveltest 移行**: master workspaceとmodel queryへ寄せ、archived shared label復元やpartial responseは別境界として残す。
  - [x] **label partial POST の laraveltest 移行**: `WithHeader("X-Partial", "1")` で422 form fragmentとsuccess replacement contentを検証し、custom `postPartialForm` helper依存を減らす。
  - [x] **label restore/version conflict の laraveltest 移行**: factory labelとproduction action/model queryでarchived restore・stale version conflictを検証し、legacy store setupを外す。
  - [x] **issue create/edit validation の laraveltest 移行**: workspace/label/issue factory graphとredirect-back assertionsへ寄せ、stale versionやpartial responseは別境界として残す。
  - [x] **issue stale/partial write の laraveltest 移行**: production action/factoryでstale version conflictと `X-Partial` create/edit form responseを検証し、custom harness依存を減らす。
  - [x] **issue list/detail/write route の laraveltest 移行残り**: CRUD画面、filter/pagination、status/comment等のcustom harness使用をfactory graphとwebtest assertionsへ段階的に寄せる。
  - [x] **discussion route の laraveltest 移行**: discussions/threads/replies/answers/moderationのcanonical routeをfactory graphとwebtest assertionsへ移し、SSE/comparison boundaryは残す。
    - [x] **discussion list/create/edit/delete route の laraveltest 移行**: filter/pagination、form validation、partial POST、optimistic conflict、answer clearing、deleteをproduction action/model assertionへ移す。
    - [x] **discussion detail/post/answer/moderation route の laraveltest 移行**: detail fragments、thread/reply create/edit/delete、answer mark、hide/unhide、markdown/canonical redirectを移す。
      - [x] **discussion detail/fragments/post create の laraveltest 移行**: detail renderer、threads/replies fragments、thread/reply create validationとpartial appendを移す。
      - [x] **discussion answer/moderation/markdown/canonical route の laraveltest 移行**: answer mark、thread/reply edit/delete/hide/unhide、markdown export、canonical workspace redirectを移す。
  - [x] **stale validation/canonical workspace test の laraveltest 移行**: issue/discussion/comment/label editのstale validationとissue canonical workspace redirectをfactory graphとwebtest assertionsへ移す。
  - [x] **label edit/archive route の laraveltest 移行残り**: label managementのlist/edit/update/archive/missing labelをfactory graphとwebtest assertionsへ移す。
  - [x] **shell/preview stateless route の laraveltest 移行**: home/locale/markdown previewをfactory graphとwebtest assertionsへ移す。
  - [x] **workspace create/list/delete route の laraveltest 移行**: workspace作成・件数list・CSRF negative・削除をfactory graphとwebtest assertionsへ移す。
  - [x] **shell/workspace presentation auth route の laraveltest 移行**: layout user/nav/i18n/auth links/validation localeをfactory graphとwebtest assertionsへ移す。
  - [x] **auth session/error page route の laraveltest 移行**: logoutとauthenticated error pageをfactory graphとwebtest assertionsへ移す。
  - [x] **styled error route の laraveltest 移行**: canonical 404とCSRF styled errorをwebtest assertionsへ移す。

- [x] **production-owned package test の legacy store fixture 除去**: actions/seeders testがschema初期化のためだけにclassic storeを使わないよう、Laravel migration baselineへ寄せる。

- [x] **discussion post/moderation actions の query-builder 化**: answer mark、activity bump、hide/unhide、reply deleteのraw SQLをLaravel query builderへ寄せる。

- [x] **issue/comment actions の query-builder 化**: status/patch/activity bump/delete/hideのsimple writeをLaravel query builderへ寄せる。

- [x] **API token actions の query-builder 化**: token lookup/list/revokeのraw SQLをLaravel query builderへ寄せる。

- [x] **pull comment actions の query-builder 化**: activity bump/delete/hide/unhideのsimple writeをLaravel query builderへ寄せる。

- [x] **pull transition/merge reservation actions の query-builder 化**: delete/close/reopen/reserve/releaseのraw SQL writeをLaravel query builderへ寄せる。

- [x] **change feed actions の query-builder 化**: changes insert/list/purgeのsimple read/writeをLaravel query builderへ寄せる。

- [x] **discussion answer clear の query-builder 化**: format変更時のanswer解除をLaravel query builderへ寄せ、残るlabel link raw SQL boundaryを明文化する。

- [x] **change high-water mark read の builder query 化**: `LatestChangeSeq`をbuilder query + raw aggregate expressionへ寄せる。

- [x] **issue list EXISTS filter の builder query 化**: label/author/label-idのEXISTS predicateを`WhereExists`へ寄せる。

- [x] **discussion reply chain EXISTS の builder query 化**: reply update/delete/hideのdiscussion chain predicateを`WhereExists`へ寄せる。

- [x] **markdown export package の root ownership 化**: production model-only markdown exportを`internal/export`からroot `export`へ移す。

- [x] **gitrepo integration package の root ownership 化**: pull request用git integrationを`internal/gitrepo`からroot `gitrepo`へ移す。

- [x] **password credential primitive の support ownership 化**: Argon2id legacy migration/bcrypt/token primitiveを`internal/auth`から`support/passwordauth`へ移す。

- [x] **live update contract package の root ownership 化**: SSE invalidation hint/hubを`internal/events`からroot `liveupdates`へ移し、framework event概念と分離する。

- [x] **pull merge lease predicate の builder query 化**: merge reservation expiryのOR predicateを`WhereGroup`へ寄せる。

- [x] **demo seed の production model/query-builder 化**: `EnsureDemoData`をplain SQL compatibility implementationからmodel/query-builder経路へ切り替える。

- [x] **master seeder existence check の model query 化**: workspace/category empty checkをmodel queryへ寄せる。

- [x] **production/internal dependency boundary の architecture test 化**: production root packagesがfrozen classic/machine compatibility internalsへ依存しないことを`go list`で固定する。

- [x] **CLI test fixture の production seed/action 化**: `internal/cli` testsがfixture準備とtoken検証にfrozen classic storeを使わないようにする。

- [x] **custom harness fixture の production action 化（non-pull）**: auth/compat/validation/SSE detail testsのfixture投入をproduction actions/modelsへ寄せ、legacy storeはcomparison construction専用に残す。

- [x] **CLI local database preparation の master seed 化**: `zatu` local modeがfresh DBでもproduction master dataを持つようにする。

- [x] **pull custom harness master seed の production seeder 化**: repo-dependent harnessのmaster data準備をlegacy store methodからproduction seederへ寄せる。

- [x] **legacy password auth fixture の model insert 化**: password migration testsのlegacy user fixtureをraw SQLからproduction model insertへ寄せる。

- [x] **README architecture inventory の Laravel Go 更新**: production root ownershipとfrozen classic/machine compatibility boundaryをREADMEへ反映する。

- [x] **pull custom harness fixture の production action/model 化**: repo-dependent harnessをcustomのまま残しつつ、pull/comment/merge reservation fixtureとassertion readをproduction actions/modelsへ移す。

- [x] **SSE custom harness fallback の production fallback 化**: fallbackを観測しないSSE testsからclassic internal/web constructionを外す。

- [x] **client API fixture backend の production migration/action 化**: `internal/client` testsのAPI server fixtureをlegacy store schema/seed/writeからLaravel migration+production seed/actionへ移す。

- [x] **production API adapter fixture の migration/action 化**: `internal/api` production adapter testsをlegacy store schema/seed/writeからLaravel migration+production seed/actionへ移す。

- [x] **storybook fixture DB write の query-builder 化**: `internal/laravelstory` のfixed-ID fixture投入をraw SQLからquery-builder `db.Values`へ寄せる。

- [x] **static asset routing の Laravel route 化**: exact `/static/*` assetをouter stdlib mountからproduction route tableへ移し、unknown pathのstyled fallbackとimmutable cache contractを保つ。

- [x] **storybook compiled host boundary の再評価**: resources/handlers分離後も `internal/laravelstory` が必要かを実験し、direct source interpretation可否をdecisionsへ記録する。

- [x] **resource route model lookup の `model.FromRoute` 化**: issue/discussion/pull detail・nested comment lookupのmanual path param parseをframework route model lookupへ寄せ、canonical redirect/error contractを保つ。

- [x] **workspace route lookup の `model.FromRouteBy` 化**: `{workspace}` slug解決をproduction route model lookupへ寄せ、counts付きworkspace readと404 contractを保つ。

- [x] **production test assertion read の model/query-builder 化**: seeder testのtable clearとlegacy password migration assertionのraw SQLをframework read/writeへ寄せる。

- [x] **workspace-scoped route table の prefix group 化**: 59件の `/w/{workspace}` repetitionをLaravel routing prefix groupへ寄せ、route name/URL/middleware contractを保つ。

- [x] **pull route table の nested prefix group 化**: feature middleware group内の `/pulls` repetitionをnested prefix groupへ寄せ、route name/URL/middleware contractを保つ。

- [x] **workspace resource route table の nested prefix group 化**: scoped group内のissues/discussions/labels repetitionをnested prefix groupへ寄せ、route name/URL contractを保つ。

- [x] **view helper URL/ref function ownership の support 化**: viewfuncsがhandlers/issues・handlers/pullsへ依存しないよう、filter-preserving URL builderとref短縮helperをsupport load/git packageへ移す。

- [x] **resource route name prefix group 化**: issues/discussions/labels/pullsのrepetitive route nameをnested routerのName prefixへ寄せ、最終name文字列を保つ。

- [x] **workspace collection route table の prefix group 化**: `/workspaces` collection registrationのpath/name repetitionをnested prefix+Name prefixへ寄せ、scoped delete contractは変えない。

- [x] **label link sync の model/query-builder 化**: issue/discussion label pivot syncのraw INSERT OR IGNORE/DELETEをbuilder/model queryへ寄せ、quiet filtering・archived link保持・duplicate input contractを保つ。

- [x] **schema object listing の query-builder 化**: production maintenanceのsqlite_master readをbuilder queryへ寄せ、ANALYZEだけSQLite operational boundaryとして残す。

- [x] **classic demo seed SQL の internal compatibility 化**: plain-SQL demo seedをroot database/demoseedからinternal/store compatibility implementationへ移し、production root側をmodel/query-builder ownerだけにする。

- [x] **production demo seed implementation の seeders ownership 化**: model/query-builder demo corpusを`database/demoseed`から`database/seeders`へ移し、upstream seeder layoutへ寄せる。

- [x] **route integer parameter parse の `Request.PathInt` 化**: resource/sub-resource handlerに残るmanual `strconv.ParseInt(PathValue)`をframework helperへ寄せ、404 contractを保つ。

- [x] **resource list query の framework pagination 化**: issues/discussions/pullsのmanual count+limit/offsetを`Builder.Paginate`へ寄せ、filter/eager-loading/page cap contractを保つ。

- [x] **numeric route parameter constraint 化**: id/cid/tidをrouting.Number constraintでrouter layerへ寄せ、non-numeric 404 contractを保つ。

- [x] **seeder existence write の `FirstOrCreate` 化**: master labelとdemo userのcount+createをframework idempotent writeへ寄せ、seed contractを保つ。

- [x] **runtime bcrypt auth の framework hash 化**: login/register/legacy migrationのbcrypt verify/make/rehashを`go.laravel.com/hash`へ寄せ、argon2id compatibilityを保つ。

- [x] **bcrypt credential check の `auth.Validate` 化**: users providerをname loginへ登録し、bcrypt検証/rehashをframework guardへ委譲しつつlegacy Argon2id fallbackを残す。

- [x] **bcrypt compatibility helperのfrozen internal分離**: production-owned seed/testをframework hashへ寄せ、legacy bcrypt helperを`support/passwordauth`からinternal compatibilityへ移す。

- [x] **pull route model bindingの直接利用**: pull detail/edit/status/pin repairのmanual path parse+ID lookupを`pullload.PullFromRoute`へ寄せる。

- [x] **workspace-scoped mutation route binding**: issue/discussion edit/delete/eventsのmanual path parse+workspace lookupをsupport loaderのscoped `FromRoute`へ寄せる。

- [x] **label route model bindingの共有化**: label edit/archiveのmanual path parse+scope checkを`labelload`のvisible-scope `FromRoute`へ寄せる。

- [x] **API token persistenceのmodel化**: api_tokensのcreate/resolve/list/delete read-writeを`models.APIToken`とrelationship eager loadへ寄せ、plaintext非保持contractを保つ。

- [x] **label link attachのrelationship化**: 検証済みlabel IDのpivot insertを`model.Attach`へ寄せ、archived-link retention用のcustom deleteは残す。

- [x] **issue comment writeのmodel builder化**: comment update/delete/hideとparent issue touchのtable queryをtype-aware model builderへ寄せる。

- [x] **pull comment writeのmodel builder化**: pull comment update/delete/hideとparent pull touchのtable queryをtype-aware model builderへ寄せる。

- [x] **discussion post writeのmodel builder化**: thread/reply/answer/moderation writeのtable queryをtype-aware model builderへ寄せ、correlated chain subqueryだけraw queryに残す。

- [x] **workspace/label writeのmodel builder化**: workspace countとlabel optimistic updateのtable queryをtype-aware model builderへ寄せる。

- [x] **issue/discussion writeのmodel builder化**: status/update/patch/answer-clearのtable queryをtype-aware model builderへ寄せ、optimistic concurrencyとconditional timestampを保つ。

- [x] **pull state writeのmodel builder化**: pull update/delete/close/reopen/merge completionをtype-aware model builderへ寄せ、reservation lease writeだけraw queryに残す。

- [x] **demo seed pivotのrelationship化**: demo issue-label pivot insertをmodel.Attachへ寄せる。

- [x] **timeline readのrelationship化**: issue/pull commentとdiscussion thread readをmodel.Related経由へ寄せる。

- [x] **change feed persistenceのmodel化**: changes tableのinsert/list/purgeをmodel builderへ寄せ、aggregate high-water markだけraw queryに残す。

- [x] **issue list filterのrelationship化**: label/author filterのcorrelated subqueryをWhereHasへ寄せる。

- [x] **comment/thread createのCreateRelated化**: issue/pull commentとdiscussion thread/reply creationをmodel.CreateRelatedへ寄せる。

- [x] **discussion reply chainのrelationship化**: reply writeのcorrelated raw EXISTSをWhereHas(thread)へ寄せる。

- [x] **label retention subqueryのmodel化**: archived label subqueryをmodel.Selectへ寄せ、pivot deleteだけdynamic table boundaryに残す。

- [x] **auth viewのnamed route化**: routePath helperを追加し、login/register viewのURL生成をnamed routeへ寄せる。

- [x] **layout navigationのnamed route化**: layout内のresource/auth/locale linkとlogout actionをroutePathへ寄せる。

- [x] **issue list/form/delete viewのnamed route化**: issue collection/show/create/events/destroyへのstatic pathをroutePathへ寄せる。

- [x] **issue detail viewのnamed route化**: detail/edit/status/markdown/delete/comment store pathをroutePathへ寄せる。

- [x] **server-side routePath ownershipの抽出**: relative named route helperをsupport/routepathへ分離し、issue status redirectへ適用する。

- [x] **discussion list/form/delete viewのnamed route化**: discussion collection/show/create/events/destroyへのstatic pathをroutePathへ寄せる。

- [x] **discussion detail viewのnamed route化**: detail/edit/markdown/delete/answer/post create pathをroutePathへ寄せる。

- [x] **workspace viewのnamed route化**: workspace collection/create/events/fragment/issue/delete pathをroutePathへ寄せる。

- [x] **label viewのnamed route化**: label collection/store/edit/archive pathをroutePathへ寄せる。

- [x] **pull viewのnamed route化**: pull collection/show/create/files/events/edit/merge/status/repair/comment pathをroutePathへ寄せる。

- [x] **issue comment mutation redirectのnamed route化**: issue comment create/delete/hide redirectをroutepathへ寄せる。

- [x] **issue mutation URLのnamed route化**: issue create/store/edit/update/destroyのserver-side URLをroutepathへ寄せる。

- [x] **pull state mutation redirectのnamed route化**: pull status/repair/merge redirectをroutepathへ寄せる。

- [x] **pull comment mutation redirectのnamed route化**: pull comment create/delete/hide redirectをroutepathへ寄せる。

- [x] **discussion mutation URLのnamed route化**: discussion create/store/edit/update/destroyのserver-side URLをroutepathへ寄せる。

- [x] **discussion nested mutation redirectのnamed route化**: discussion post/reply/answer/hide/delete redirectをroutepathへ寄せる。

- [x] **issue comment form URLのnamed route化**: issue comment edit/delete form action/cancelをroutepathへ寄せる。

- [x] **pull comment form URLのnamed route化**: pull comment edit/delete form action/cancelをroutepathへ寄せる。

- [x] **discussion post form URLのnamed route化**: discussion thread/reply edit/delete form action/cancelをroutepathへ寄せる。

- [x] **discussion detail URL helperの重複排除**: 未使用のhardcoded discussionload.URLとwrapperを削除する。

- [x] **label mutation URLのnamed route化**: label store/update/archive redirectとedit form actionをroutepathへ寄せる。

- [x] **workspace entry redirectのnamed route化**: workspace create/home redirectをroutepathへ寄せる。

- [x] **pull mutation URLのnamed route化**: pull create/edit/updateのserver-side URLをroutepathへ寄せる。

- [x] **issue list query URLのnamed route化**: issue status/label/page/fragment query URL生成をroutepathへ寄せる。

- [x] **pull list query URLのnamed route化**: pull status/page query URL生成をroutepathへ寄せる。

- [x] **discussion list query URLのnamed route化**: discussion filter/page/fragment query URL生成をroutepathへ寄せる。

- [x] **pull file line URLのnamed route化**: diff line comment open URLのbaseをroutepathへ寄せる。

- [x] **discussion category filter URLのnamed route化**: category badge linkをroutepathのquery paramsへ寄せる。

- [x] **shared comment action URLのnamed route化**: issue/pull comment edit/hide/unhide/deleteリンクをroutepathへ寄せる。

- [x] **discussion post action URLのnamed route化**: thread/reply edit/hide/unhide/deleteリンクをroutepathへ寄せる。

- [x] **detail live list URLのnamed route化**: issue/discussion detailのdata-live-listをroutepathへ寄せる。

- [x] **workspace destroy route binding/redirectの整理**: workspace削除をFromRoute bindingとnamed redirectへ寄せる。

- [x] **pull create form URLのnamed route化**: pull create form action/cancelをroutepathへ寄せる。

- [x] **live fragment endpointのnamed route化**: detail live-updateのfragment URLをbase path連結から個別named routeへ寄せる。

- [x] **detail auxiliary linkのroute base化**: detail label filter/login nextリンクのpath baseをnamed routeへ寄せる。

- [x] **markdown issue reference URLのnamed route化**: production markdownのissue参照link生成をroutepathへ寄せる。

- [x] **change high-water markのmodel aggregate化**: changes.seqのMAX集計をmodel builder aggregateへ寄せる。

- [x] **discussion nested route lookupのrelationship query化**: thread/reply編集系のroute lookupを全件eager load+scanからrelationship queryへ寄せる。

- [x] **pull merge lease writeのmodel builder化**: merge reservation acquire/releaseをtype-aware model builderへ寄せ、updated_at非touchを保つ。

- [x] **canonical workspace redirectのcurrent route generation化**: cross-workspace redirectをpath prefix連結からmatched named route生成へ寄せる。

- [x] **label link replacementのrelationship sync化**: dynamic pivot deleteをrelationship read/detach/attachへ寄せ、archived retentionを保つ。

- [x] **error page classificationのroute name化**: localized error key選択をURL path文字列匹配からmatched route nameへ寄せる。

- [x] **hide reason入力のdeclarative validation化**: comment moderation endpointのhide reasonをframework validationへ寄せる。

- [x] **enum mutation入力のdeclarative validation化**: status/archive/answer/merge methodのfinite vocabularyをframework validationへ寄せる。

- [x] **fragment ID query parsingの共通化**: live fragment endpointのids解析をissue/discussion/pullで共有する。

- [x] **markdown preview URLのroute生成化**: markdown-editor.jsのlocation path推測をserver-rendered named route URLへ置き換える。

- [x] **markdown preview入力境界の確認**: global TrimStringsによりframework bindingへ移せないことを確認し、whitespace regression testで固定する。

- [x] **pull files redirectのnamed route化**: anchored comment作成後のfiles URLをdetail path連結からpulls.files routeへ寄せる。

- [x] **locale endpoint判定のroute name化**: lang redirect回避判定を `/locale` path文字列からmatched routeへ寄せる。

- [x] **production authURL template funcの退役**: named route query生成へ移行済みの未使用helperをviewfuncsから外す。

- [x] **preview workspace lookupのroute model binding化**: scoped previewのslug再検索をFromRouteByへ寄せ、count不使用を保つ。

- [x] **discussion list queryのframework binding化**: answered/sort/pageの forgiving query parseを `QueryInto` validationへ寄せる。

- [x] **issue list queryのframework binding化**: status/sort/page/labelの forgiving query parseを `QueryInto` validationへ寄せ、search queryとのstatus優先順位を保つ。

- [x] **pull list queryのframework binding化**: status/sort/pageのquery parseを `QueryInto` validationへ寄せ、unknown statusの404を保つ。

- [x] **list fragment query生成のroute params化**: issue/discussion fragment URLのquery文字列切り出しをurls.Params共有へ寄せる。

- [x] **discussion replies thread queryのdeclarative validation化**: required thread idのparse/min checkを `QueryInto` へ寄せ、legacy 400 keyを保つ。

- [x] **issue comment write scopeのrelationship query化**: update/delete/hideのissue_id手動条件を `model.Related(...,"comments")` へ寄せる。

- [x] **pull comment write scopeのrelationship query化**: update/delete/hideのpr_id手動条件を `model.Related(...,"comments")` へ寄せる。

- [x] **discussion thread write scopeのrelationship query化**: thread update/delete/hide/answerのdiscussion_id手動条件を `model.Related(...,"threads")` へ寄せる。

- [x] **discussion reply write scopeのrelationship query化**: reply root scopeをthread relationshipへ寄せ、残るanswer clearのthread scopeも揃える。

- [x] **issue workspace scopeのrelationship query化**: list/detail/patchのworkspace_id手動条件をworkspace `issues` relationshipへ寄せる。

- [x] **discussion workspace scopeのrelationship query化**: list/detail lookupのworkspace_id手動条件をworkspace `discussions` relationshipへ寄せ、issue残差も揃える。

- [x] **form trim二重実装の整理**: auth/label formの手動TrimSpaceをglobal TrimStrings middlewareへ一元化する。

- [x] **list search query trimのmiddleware一元化**: issue/discussion/pull listの手動TrimSpaceをglobal query transformへ寄せる。

- [x] **draft cleanup cookie付与のhelper統一**: issue/discussion formの手動cookie literalを `draft.WithCookie` へ寄せる。

- [x] **pull file comment query URLのroute params化**: diff行comment URLのurl.Values手動連結を `pulls.files` named route paramsへ寄せる。

- [x] **legacy AuthURL helperのfrozen webへの移動**: production supportからclassic-only query連結helperを下げる。

- [x] **classic locale middleware/endpointのfrozen webへの移動**: stdlib WithLocale/SetLocale/context stateをproduction uimessagesからinternal/webへ下げる。

- [x] **pull open-line queryのframework binding化**: path/line/sideのforgiving parseを `QueryInto` へ寄せ、invalid sideの非表示を保つ。

- [x] **label archive inputのframework binding化**: manual FormValue受けを `ValidateInto` へ寄せ、invalid enumのlegacy 400を保つ。

- [x] **discussion nested route model binding**: thread/reply編集系のPathInt抽出をrelationship `FromRoute` へ移す。

- [x] **discussion answer targetのrelationship route binding化**: `{cid}` のmanual parseをやめ、対象threadをdiscussion配下でbindする。

- [x] **path-derived ResolveLocale wrapperの退役**: production error/fallback/internal callerをexplicit route boolean版へ寄せる。

- [x] **label link replacementのrelationship Sync化**: archived retained setをdesired keysへ畳み込み、manual detach/attach diffをframework syncへ移す。

- [x] **workspace resource creationのCreateRelated化**: issue/discussion insertのworkspace foreign key assignmentをrelationshipへ移す。

- [x] **workspace label creationのCreateRelated化**: workspace scoped label insertをWorkspace labels relationshipへ移し、shared labelだけstandalone createへ残す。

- [x] **Accept-Language parser ownershipのshared化**: frozen web専用export/testをやめ、production uimessagesの内部testへ移す。

- [x] **legacy ParsePage helperの退役**: framework query bindingへ移行後にunusedとなったmanual parserを削除する。

- [x] **simple model updateのautomatic touch化**: unconditional `updated_at` 手動代入をbuilder touchへ委譲する。

- [x] **zatu local backend の legacy store embedding 除去**: localBackendが全Backend methodをproduction load/actionでimplement済みかを確認し、embedded fallbackとschema ownership残差を小さく外す。
- [x] **zatu local CLI testsのproduction backend化**: localOptionsがclassic store seamへ寄っている既存testを default localBackend へ段階移行し、frozen output/error contractの差分を分類する。
- [x] **classic comparison API constructor boundary の分離判断**: `internal/api` に残る `NewClassic` / classic合成adapterと `NewLaravel` production adapterのpackage boundaryを inventory し、移せる最小単位だけ分ける。
- [x] **classic storybook の legacycontract alias identity 修正**: minigoが `[]store.Label` と `[]legacycontract.Label` を別型扱いしてstorybook全体が落ちるため、classic fixture literalのowner typeを寄せて `make test-storybook` を復旧する。
- [x] **mutation redirect fragment の response helper 化**: comment/thread/post mutationのPRG redirectでdetail URLへ `#comment-N` / `#thread-N` を手動連結している箇所を `Response.WithFragment` へ寄せ、Location文字列とstatus/anchor contractを変えない。cancel linkやview modelのhrefはresponse redirectではないため対象外にする判断をdecisions/sketchへ記録する。
- [x] **label ownership ordering の framework ordering 化**: visible label name lookupでworkspace own rowをshared rowより先に選ぶ raw orderingを `InOrderOf` + id tie-breakへ寄せ、visible scope外のworkspaceが混ざらない前提と選択contractをdecisions/sketchへ記録する。
- [x] **created_at ordering の Latest/Oldest 化**: production model queryのcreated_at明示 `OrderBy`/`OrderByDesc` をframeworkの `Latest`/`Oldest` へ寄せ、list sortとtimeline order、id tie-breakを変えない。単なる命名置換で意味が薄れる箇所は残すか判断しdecisions/sketchへ記録する。
- [x] **existence probe の Exists 化**: 存在確認だけに `Count`/`First` を使っているproduction model queryをframeworkの `Exists` へ寄せ、not-found/optimistic-concurrency contractを変えない。workspace削除制限のように件数そのものが意味を持つ箇所は `Count` に残す判断をdecisions/sketchへ記録する。
- [x] **workspace route key の RouteKeyName 化**: Workspaceのcanonical route keyを `RouteKeyName` でslugへ宣言し、route lookupとmodelを既に持つnamed route生成をframeworkのmodel route keyへ寄せる。raw path valueや入力slugしか持たない境界は文字列のまま残し、URL contractを変えない判断をdecisions/sketchへ記録する。
- [x] **simple equality predicate の WhereEq/OrWhereEq 化**: production query builderの固定 `=` predicateをframeworkの `WhereEq`/`OrWhereEq` へ寄せる。範囲比較やraw SQL、case-insensitive searchなどexact equivalentでないpredicateは残し、query contractを変えない判断をdecisions/sketchへ記録する。
- [x] **simple comparison predicate の WhereGt/Lt/Le 化**: production query builderの単純な範囲比較をframeworkのcomparison helperへ寄せる。conditional CASEやraw SQL expressionなどexact equivalentでないpredicateは残し、merge lease/change feed contractを変えない判断をdecisions/sketchへ記録する。
- [x] **merge lease predicate の model scope 化**: pull delete/close/reserve/mergeに重複するactive merge lease否定条件を `models.PullRequest` parameterized scopeへ集約する。leaseのnull/expired semantics、statusやtoken条件はscopeへ入れない判断をdecisions/sketchへ記録する。
- [x] **discussion answer predicate の scope reuse**: relationship aggregate用のanswered scopeをplain model scopeへ切り出し、answer mark/clear write queryでも再利用する。is_answer以外のdiscussion ownershipやformat判定はscopeへ入れない判断をdecisions/sketchへ記録する。
- [x] **title/body search predicate の model scope 化**: issue/pull/discussion listで重複するcase-insensitive title/body substring predicateを各modelのparameterized scopeへ集約する。SQL LIKE wildcard semanticsへ変えずraw expressionを残す判断をdecisions/sketchへ記録する。
- [x] **単腕conditional query clause の Builder.When 化**: expected version、optional list filter、workspace count projectionなど「条件が真のときだけ1つのclauseを足す」query構築をframeworkの `When` へ寄せる。if/elseやloop、複数候補から状態を選ぶ分岐は対象外にする判断をdecisions/sketchへ記録する。
- [x] **label visibility scope の grouping ownership 正規化**: `LabelVisibleInWorkspace` 内の手動 `WhereGroup` を取り除き、`.Scope` の自動groupingへ委譲する。直接ORをbuilderへ書く特殊caseではないことをdecisions/sketchへ記録する。
- [x] **pull open state predicate の model scope 化**: close/reserve/merge/list defaultで共有するopen pull条件を `PullRequestOpen` scopeへ集約する。closed/mergedのfilterやerror classificationはscopeへ入れない判断をdecisions/sketchへ記録する。
- [x] **active label predicate の model scope 化**: link validation/name lookup/demo seedingで共有するarchivedでないlabel条件を `LabelActive` scopeへ集約する。管理画面のdynamic archived filterとvalidation ruleは対象外にする判断をdecisions/sketchへ記録する。
- [x] **API token primary key delete の model.Delete 化**: hash idだけを持つtoken revokeをbuilder queryではなくframeworkのmodel deleteへ寄せる。relationship-scoped deleteやconditional deleteは対象外にし、missing semanticsの翻訳をdecisions/sketchへ記録する。
- [x] **nullable workspace equality の WhereEq nil pointer 化**: label restore lookupのshared-or-owned workspace分岐をframeworkのnil equality semanticsへ寄せる。explicit shared-only queryは `WhereNull` のまま残す判断をdecisions/sketchへ記録する。
- [x] **primary key read の Builder.Find 化**: production model queryでprimary key equality + `First` を行うreadをframeworkの `Builder.Find`/`model.Find` へ寄せ、relationship-scoped readでも同じlookup vocabularyを使う。write predicate、existence probe、id以外のlookupは対象外にする判断をdecisions/sketchへ記録する。
- [x] **label kind predicate の model scope 化**: label validation/link validation/picker/search/seedingに重複するkind equalityを `models.Label` parameterized scopeへ集約する。archivedやvisibilityと合成せず、validation rule APIなどscopeを受け取れない境界は残す判断をdecisions/sketchへ記録する。
- [x] **merge reservation ownership predicate の model scope 化**: pull merge release/mark mergedに重複するmerge_token ownership equalityを `models.PullRequest` parameterized scopeへ集約する。open statusやinactive leaseとの合成はcallerへ残し、error classificationのrow inspectionは対象外にする判断をdecisions/sketchへ記録する。
- [x] **workspace ByID lookup の Builder.Find 化**: `support/workspace` のdynamic column helper経由になっているid lookupをframeworkの `Builder.Find` へ寄せ、slug lookup/route lookupとの分担を明確化する。slugはroute keyでもprimary keyではないためexplicit equalityを残す判断をdecisions/sketchへ記録する。
- [x] **label create の FirstOrCreate 化**: `CreateLabel` のlookup-or-insertをframeworkのrace-safeな `model.FirstOrCreate` へ寄せ、archived label restoreのconditional updateはdomain writeとして残す。workspace ownershipはrelationship writeではなくidentity attributesとして扱う判断をdecisions/sketchへ記録する。
- [x] **activity sort ordering の model scope 化**: issue/discussion/pull listに重複するnewest/oldest orderingとid tie-breakerをmodel scopeへ集約する。固定のchronological eager loadingやfrozen classic comparison storeは対象外にする判断をdecisions/sketchへ記録する。
- [x] **user name predicate の model scope 化**: token administration、legacy password migration、issue author searchに重複するusers.name equalityを `models.User` parameterized scopeへ集約する。framework auth内部のcredential lookupやcase-insensitive label検索は対象外にする判断をdecisions/sketchへ記録する。
- [x] **workspace slug predicate の model scope 化**: delete/support lookup/demo seedingに重複するworkspaces.slug equalityを `models.Workspace` parameterized scopeへ集約する。slugはroute keyだがprimary keyではないため `Find` 化はせず、`FromRoute`/`Find`/slug scopeの分担をdecisions/sketchへ記録する。

- [x] **Inertia build asset serving hardening tests**: `/build`配信はgzip/ETag/immutableまで確認済みだが、cache invalidation、HEAD/range、小さいassetでのgzip効率、symlink/irregular fileなどdeployment artifact固有の端条件は未評価。unit/feature testで現行挙動を固定し、明らかなcorrectness問題だけ最小修正して `inertia-prototype-notes.md` / `inertia-rewrite.md` へ記録する。

- [x] **Inertia list SSE updated announcement parity**: issue listとworkspace indexではSSE partial reload自体は動くが、classic fragment clientの `Updated.` announcementがない。filter外イベントや無変化resyncで過剰announceしないよう、reload前後の該当props snapshotが変わった時だけpolite live regionへ通知し、実ブラウザで外部変更/無変化/フィルタ外を確認する。

- [x] **Markdown paragraph-interrupting HTML block parity**: goldmarkは段落直下の空行なしtype-6 HTML block開始で段落を中断し、空行までをraw HTML blockとしてomitするが、client rendererはinline HTMLとしてtagだけ落とし本文を残す。代表の `<div>`/block tagについてgoldmark側のDOM semanticsへ寄せ、component testでinline `<span>` との境界を固定する。parserが行頭indentを落とす限界はdocsへ記録する。

- [x] **Inertia build asset cache contract refinement**: `/build` cache invalidationはmodtime+sizeなので、mtimeまで同一のsame-size artifact replacementではstale cacheが残る。content-hash assetsはimmutable contractどおりcacheし、manifestなどnon-immutable fileはcacheしない構成へ寄せて、metadata一致への依存と不要なper-request statを減らす。docsとtestを更新する。

- [x] **Markdown GFM autolink edge parity**: `www.`/email/HTTP autolinkの代表caseは揃ったが、trailing punctuation（`*`/`_`/`~`）、entity-like suffix、apostrophe、`ftp://`などgoldmark linkify testdataのedgeが残る。upstream parserを丸ごと複製せずに小さく埋められるcaseをcomponent testで固定し、残るnon-goalをdocsへ記録する。

- [x] **Markdown special HTML block parity**: `<script>`/`pre`/`style`/`textarea`/commentが段落を中断した時、goldmarkは終端行までをHTML blockとしてomitし、終端後の本文を別paragraphとして残す。type-6向けinline transformではparagraph分割と後続block消去を表現できないため、document transformで代表caseを揃え、indentや処理命令/CDATAなど残るedgeを記録する。

- [x] **Markdown processing/CDATA HTML block parity**: comment/script系に揃えたdocument transformへ、processing instruction・declaration・CDATAの終端规则を追加する。TanStack parserがclosed constructを1つの`inlineHtml` nodeへまとめるため小さく実装し、unterminated/parser unrecognized formは残差分として記録する。

- [x] **Build asset symlink deployment semantics**: `/build` の `os.Root` がsymlinked release directoryを一度openすると旧targetへpinされるはずなので、atomic symlink swap中に長寿命processが新manifestを混在配信しないことをunit testで固定し、restart前提deploymentとの整合をdocsへ記録する。

Guides referenced below are in the `modern-web-guidance` catalog (`.agents/skills/modern-web-guidance/`): run `npx -y modern-web-guidance@latest retrieve "<id>"` before implementing. Prefer declarative HTML/CSS; JavaScript is allowed only when its behavior can be verified via the storybook (`docs/ja/decisions.md` "JavaScript 方針") — entries marked **JS** need a `/static/` external file (CSP `script-src 'self'`; inline `<script>` stays blocked). When the first JS file lands, update the "No JavaScript." claim in `layout.html`'s footer.
