#!/usr/bin/env bash
set -euo pipefail
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
. "$HERE/assert.sh"
. "$HERE/../scripts/lib.sh"
. "$HERE/../scripts/version.sh"
. "$HERE/../scripts/detect.sh"

# latest_upstream_tag 走 gh stub，见 tests/stubs/gh
PATH="$HERE/stubs:$PATH"

assert_eq "$(latest_upstream_tag)" \
  v1.14.0-beta.5-reF1nd.1 "latest_upstream_tag：按版本序取首个，且不漏 -reF1nd.1"

# Important-9：reF1nd 是第三方，git 允许 tag 名含单引号/反引号/$( 等 shell
# 特殊字符（已实测验证）。这个值后续会插值进 release.yml 的多处 shell 文本，
# 不做白名单校验就是脚本注入。
#
# 包一层子 shell 再调用：latest_upstream_tag 校验失败时走 die()，die 直接
# exit——若不隔离在子 shell 里，会把整个测试脚本一并炸穿，assert_fail 的
# else 分支永远执行不到。
try_malicious_tag() { ( latest_upstream_tag ); }
export GH_STUB_MALICIOUS_TAG=1
assert_fail "latest_upstream_tag 拒绝含 shell 特殊字符的 tag 名" try_malicious_tag
unset GH_STUB_MALICIOUS_TAG

# decide_build <base> <cur_base> <branch_sha> <latest_target_sha> <force>
assert_eq "$(decide_build v1.1-reF1nd v1.0-reF1nd aaa aaa false)" true  "上游出新版 → 构建"
assert_eq "$(decide_build v1.0-reF1nd v1.0-reF1nd aaa '' false)"  true  "基点相同但从未发布 → 构建"
assert_eq "$(decide_build v1.0-reF1nd v1.0-reF1nd bbb aaa false)" true  "patch 栈变了 → 构建"
assert_eq "$(decide_build v1.0-reF1nd v1.0-reF1nd aaa aaa false)" false "毫无变化 → 跳过"
assert_eq "$(decide_build v1.0-reF1nd v1.0-reF1nd aaa aaa true)"  true  "force → 构建"

# 使用真实的 git 历史和 step 输出，验证 prepare 实际收到的开关。
. "$HERE/fixture.sh"
d=$(mktemp -d)
make_fixture "$d" conflict
detect_release() (
  cd "$d" || exit 1
  export GITHUB_REPOSITORY=example/sing-box GITHUB_OUTPUT="$d/output" GITHUB_STEP_SUMMARY="$d/summary"
  : > "$GITHUB_OUTPUT"
  : > "$GITHUB_STEP_SUMMARY"
  BASE_TAG=${1:-v1.1-reF1nd} bash "$HERE/../scripts/detect.sh" || exit 1
  cat "$GITHUB_OUTPUT"
)

open_prs='[
  {"state":"open","head":"example:auto/resolve-v1.0-reF1nd-moonfruit","base":"base/v1.0-reF1nd-moonfruit","html_url":"https://github.com/example/sing-box/pull/21"},
  {"state":"open","head":"example:auto/resolve-v1.1-reF1nd-moonfruit","base":"base/v1.1-reF1nd-moonfruit","html_url":"https://github.com/example/sing-box/pull/22"}
]'
export GH_STUB_PRS="$open_prs"
assert_contains "$(detect_release)" "should_build=false" "已有同版本审查 PR 时跳过准备和发布"
assert_contains "$(cat "$d/summary")" "https://github.com/example/sing-box/pull/22" "摘要指向待审查的同版本 PR"
assert_contains "$(FORCE=true detect_release)" "should_build=false" "强制重建也不覆盖待审查的分支"
GH_STUB_PRS=$(jq '.[1].base = "main"' <<< "$open_prs")
assert_contains "$(detect_release)" "should_build=true" "目标分支不同的 PR 不阻止发布"
GH_STUB_PRS=$(jq '.[1].state = "closed"' <<< "$open_prs")
assert_contains "$(detect_release)" "should_build=true" "只有旧版本开放、同版本已关闭时继续发布"
GH_STUB_PRS=$(jq '.[1].head |= sub("^example:"; "other:")' <<< "$open_prs")
assert_contains "$(detect_release)" "should_build=true" "其他 fork 的同名分支不阻止发布"
GH_STUB_PRS='[]'
assert_contains "$(detect_release)" "should_build=true" "没有审查 PR 时继续发布"
GH_STUB_PRS="$open_prs"
git -C "$d" tag v1.1-reF1nd-moonfruit v1.1-reF1nd
assert_contains "$(detect_release)" "should_build=true" "旧修订的审查 PR 不阻止同基点的 .1 版本"
unset GH_STUB_PRS
assert_fail "查询审查 PR 失败时中止，避免覆盖已有分支" detect_release
git -C "$d" tag v1.0-reF1nd-moonfruit moonfruit
assert_contains "$(detect_release v1.0-reF1nd)" "should_build=false" "没有版本变化时无需查询 PR"
rm -rf "$d"
