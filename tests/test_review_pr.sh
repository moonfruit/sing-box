#!/usr/bin/env bash
set -euo pipefail
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
. "$HERE/assert.sh"
. "$HERE/fixture.sh"
. "$HERE/../scripts/lib.sh"

d=$(mktemp -d); make_fixture "$d" clean
# 造出「上一版」这个真实存在的已发布 tag（这是唯一允许手动摆放的东西：一个已发布
# 版本天然就是一个 git tag）。v1.0-reF1nd-moonfruit 才是旧基点 v1.0-reF1nd 下的
# 上一版，由脚本从本地 tag 反查。
git -C "$d" tag v1.0-reF1nd-moonfruit moonfruit
( cd "$d" && bash "$HERE/../scripts/rebase.sh" v1.1-reF1nd moonfruit )
# 模拟「Pi 解决冲突时顺带对 patch 做了改动」，让新旧两版的 range-diff 里
# 真的出现一行差异，而不只是「同一个提交换了个 SHA」这种平凡等价。
printf 'line1\npatched\nextra\n' > "$d/app.go"
( cd "$d" && git add -A && git commit -q --amend -m 'personal patch' )

log_file=$(mktemp); printf '我把两侧改动合并了。\n' > "$log_file"
prev=$( cd "$d" && . "$HERE/../scripts/review-pr.sh" && resolved_prev_target v1.0-reF1nd )
assert_eq "$prev" v1.0-reF1nd-moonfruit \
  "resolved_prev_target 从 git tag 反查旧基点下的上一版，而非依赖 detect 的 prev_target（相对新基点算，此刻恒空）"

report="$d/.git/review.md"
url=https://github.com/example/sing-box/actions/runs/172/artifacts/1234
render_review() (
  cd "$d"
  . "$HERE/../scripts/review-pr.sh"
  review_markdown v1.0-reF1nd v1.1-reF1nd v1.1-reF1nd-moonfruit "$log_file" "$@"
)

# 即使完整报告很短，PR 也只展示提交对照，行级差异始终留在下载的报告里。
render_review > "$report"
body=$(render_review "$url")

assert_contains "$body" "v1.0-reF1nd"            "正文含旧基点"
assert_contains "$body" "v1.1-reF1nd"            "正文含新基点"
assert_contains "$body" "我把两侧改动合并了。"    "正文含 Pi 的说明"
assert_contains "$body" "range-diff"             "正文含 range-diff 段落"
assert_contains "$body" "/ship"                  "正文含放行说明"
assert_contains "$body" "git rebase --onto"      "正文含人工接管命令"
assert_contains "$body" "]($url)" "正文直链到本次上传的报告"
assert_contains "$body" "personal patch" "短正文保留提交对照"
assert_eq "$(grep -c 'extra' <<< "$body")" 0 "短正文也不含行级差异"
assert_ok "短报告含真实的行级差异" grep -q 'extra' "$report"
assert_ok "完整报告保留 Pi 的说明" grep -q '我把两侧改动合并了。' "$report"

# Minor：解决日志为空时拒绝生成 PR 正文，而不是悄悄贴出一段空白的
# 「Pi 的解决说明」——空日志本身就说明上一步没有正常留痕，该早失败。
empty_log=$(mktemp)
assert_fail "解决日志为空时拒绝生成报告" bash -c \
  "cd '$d' && . '$HERE/../scripts/review-pr.sh' \
   && review_markdown v1.0-reF1nd v1.1-reF1nd v1.1-reF1nd-moonfruit '$empty_log'"
rm -f "$empty_log"

# beta.6 的 range-diff 本身就超过 GitHub 的 65536 字符上限。
printf 'long-diff-%070000d\n' 1 >> "$d/app.go"
git -C "$d" commit --amend -qam 'personal patch'
render_review > "$report"
body=$(render_review "$url")
assert_ok "超长 range-diff 的正文符合上限" test "$(printf '%s\n' "$body" | wc -c)" -le 65536
assert_contains "$body" "personal patch" "保留提交对照"
assert_contains "$body" "我把两侧改动合并了。" "优先保留解决说明"
assert_contains "$body" "]($url)" "附上完整报告的下载入口"
assert_contains "$body" "/ship" "缩短后仍可放行"
assert_ok "完整报告保留原始差异" grep -q 'long-diff-' "$report"

# 新文件另作一次提交，以免 Git 不再把上面的小补丁配成一对。
printf 'new file\n' > "$d/new.go"
git -C "$d" add new.go
git -C "$d" commit -qm 'additional patch'
body=$(render_review "$url")
assert_contains "$body" "new.go" "正文含新触及的文件"

# 单独一份超长的多字节日志也必须能开 PR，并尽量保留提交对照与新触及的文件。
printf '超长日志🚀%.0s' {1..18000} > "$log_file"
printf '日志末尾\n' >> "$log_file"
render_review > "$report"
body=$(render_review "$url")
assert_ok "超长日志的正文符合上限" test "$(printf '%s\n' "$body" | wc -c)" -le 65536
assert_contains "$body" "v1.1-reF1nd-moonfruit" "精简正文保留目标版本"
assert_contains "$body" "git rebase --onto" "精简正文保留接管命令"
assert_contains "$body" "/ship" "精简正文保留放行说明"
assert_contains "$body" "]($url)" "精简正文保留下载链接"
assert_contains "$body" "personal patch" "日志超长时保留提交对照"
assert_contains "$body" "new.go" "日志超长时保留新触及的文件"
assert_ok "完整报告保留多字节日志末尾" grep -q '🚀日志末尾' "$report"

# 提交标题本身也可能超过限制。
printf 'long-title-%070000d\n' 1 | git -C "$d" commit --amend -q -F -
render_review > "$report"
body=$(render_review "$url")
assert_ok "提交对照超长时正文仍符合上限" test "$(printf '%s\n' "$body" | wc -c)" -le 65536
assert_contains "$body" "]($url)" "提交对照超长时保留下载链接"
assert_contains "$body" "/ship" "提交对照超长时保留放行说明"
assert_ok "完整报告保留超长标题" grep -q 'long-title-' "$report"

# 首次发布时没有可比的补丁，仍然提供报告。
git -C "$d" tag -d "$prev" >/dev/null
render_review > "$report"
body=$(render_review "$url")
assert_contains "$body" "没有上一版" "无上一版时说明无法比较"
assert_contains "$body" "]($url)" "无上一版时也有下载链接"
assert_ok "无上一版时报告仍保留完整日志" grep -q '🚀日志末尾' "$report"

rm -rf "$d" "$log_file"
