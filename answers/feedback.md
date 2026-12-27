# minigo の感想

課題1と課題4では `inspect refs` が特に役に立った。メソッド名から直接参照と interface 経由を分けて表示でき、同じ signature の interface と wrapper を `alike` に出した main 版のおかげで、戻り値変更の影響先を見落としにくかった。課題4では JSON の `refs` / `via_interface` を小さな Go script に流し込んで再実行可能な CSV にできた。

build tag の除外が notes に出るのも便利だった。ただし story と e2e は別々に実行して結果を統合する必要があった。interface 経由の候補も最終的にはコードを見て意味を判断した。`minigo` は型チェックではないので、実装変更や実行時挙動の検証は Go の toolchain と test に任せた。

`run`、REPL、`vet`、intrinsics generation は使わなかった。今回はコードを実行する task ではなく、source reference の調査と通常の Go 実装が中心だったため。依存の module cache が無い場合、最初の checkout から `--in modernc.org/sqlite` では source を見つけられず、module proxy も 403 だった。source を取得してその module root に移る手順が必要だった。

ユーザーの指示で `@latest` も確認したが、v0.2.1 には `inspect` が無かった。clone した `main` には `inspect` があり、同名 interface / wrapper の `alike` 表示も調査に合っていた。今回の範囲では main の方が使いやすかった。
