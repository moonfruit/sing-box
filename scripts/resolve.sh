#!/usr/bin/env bash
# 在真实的 rebase 冲突现场调用 Pi，然后跑三道闸门。
# 不预先把上下文切片喂给模型：冲突未必是「同一处代码被改动」，也可能是
# 「上游变更了别处的 API，patch 必须跟着适配另一个文件」，后者只能靠探索发现。
set -euo pipefail

RESOLVE_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=scripts/lib.sh
. "$RESOLVE_DIR/lib.sh"
# shellcheck source=scripts/rebase.sh
. "$RESOLVE_DIR/rebase.sh"

# 日志必须落在工作树之外：resolve_conflicts 用 git add -A 收拢模型的改动，
# 工作树内的日志会被一并提交进 patch，随发布源码永久留存并逐次增长。
# .git/ 目录天然不在 add 的范围内。
RESOLVE_LOG=${RESOLVE_LOG:-$(git rev-parse --git-dir 2>/dev/null || echo .)/pi-resolution.md}

# build_prompt <cur_base> <new_base> [orig_tip]
build_prompt() {
  local cur=$1 new=$2 orig=${3:-ORIG_HEAD} conflicts patch_files msg
  conflicts=$(git diff --name-only --diff-filter=U)
  # 冲突现场里 HEAD 已经站在新基点上（rebase --onto 先把 HEAD 移到那，再逐个
  # 重放 patch 提交）。$cur..HEAD 因此是「上游改了什么」，不是「patch 碰了什么」。
  # patch 自己的提交区间是 $cur..ORIG_HEAD —— ORIG_HEAD 是 rebase 开始前
  # 分支原本指向的提交，即 patch 栈变基前的旧 tip。
  patch_files=$(git log --name-only --format= "$cur..$orig" 2>/dev/null \
                | sort -u || true)
  msg=$(git log -1 --format=%B REBASE_HEAD 2>/dev/null || printf '(无法读取)')

  cat <<PROMPT
你正处在一次 git rebase 的冲突现场：仓库中的个人 patch 正在从基点 ${cur}
搬到 ${new}。请解决冲突，使 patch 的原始意图在新基点上继续成立。

正在被应用的 patch，其提交说明如下（它解释了每处改动的原因，是关键上下文）：

${msg}

冲突文件：
${conflicts}

该 patch 原本触及的文件：
${patch_files}

请按以下顺序工作：

1. 先判定冲突成因属于哪一类：
   (a) 上游改动与 patch 落在同一处代码；
   (b) 上游变更了别处的 API/签名，patch 必须跟着适配。
   用 \`git log -p ${cur}..${new}\` 查阅区间内的上游改动来判断。
2. 若属于 (b)，必须检查该 patch 触及的所有文件以及相关调用点，
   不要只改冲突文件。
3. 解决冲突，删除全部冲突标记。
4. 自行运行
   \`CGO_ENABLED=0 go build -o /dev/null -tags "\$(cat release/DEFAULT_BUILD_TAGS),with_purego" -ldflags "\$(cat release/LDFLAGS)" ./cmd/sing-box\`
   与 \`go test -tags "\$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -ldflags "\$(cat release/LDFLAGS)" -skip '${GATE_TEST_SKIP}' ./...\`
   验证，直到通过。构建必须带 with_purego 且关闭 CGO：
   with_naive_outbound 的 CGO 版本需要 Chromium 工具链才能链接 libcronet.a，
   这里没有。构建和测试都需要 release/LDFLAGS，其中的 -checklinkname=0 允许
   oomkiller 和 libbox 引用标准库内部符号。测试还需跳过在本机没有权限运行的用例。
5. 最后用中文简述你的判断与改动理由。不要执行任何 git commit 或 git rebase 命令。
PROMPT
}

gate_markers() {
  log "闸门①：冲突标记扫描"
  # assert_no_markers 命中标记时会调用 die（内部直接 exit），
  # 必须包一层子 shell，否则会连带炸穿本脚本，
  # 让 resolve_conflicts 里紧随其后的 ORIG_HEAD 回退永远执行不到。
  ( assert_no_markers )
}

# CI 中，模型和被测 Go 代码只在挂载了源码的容器内运行。定时 Go 检查直接用本机工具链。
resolve_run() {
  if [[ -n "${PI_CONTAINER:-}" ]]; then
    docker exec -i "$PI_CONTAINER" "$@"
  else
    "$@"
  fi
}

gate_build() {
  [[ -z "${SKIP_GO_GATES:-}" ]] || { log "闸门②：已跳过"; return 0; }
  log "闸门②：go build"
  # 按 build job 的 purego 变体来编：DEFAULT_BUILD_TAGS 含 with_naive_outbound，
  # 其 CGO 版本要链接 cronet-go 用 Chromium clang/lld 预编译的 libcronet.a，
  # runner 自带的 gcc/ld 报 "skipping incompatible" 而链接失败。purego 不链接
  # C 代码，Go 侧的类型检查与链接照样完整覆盖，足以承担这道闸门的职责。
  # -o /dev/null：不在工作区里留下 sing-box 二进制。
  resolve_run env CGO_ENABLED=0 go build -o /dev/null \
    -tags "$(cat release/DEFAULT_BUILD_TAGS),with_purego" \
    -ldflags "$(cat release/LDFLAGS)" ./cmd/sing-box
}

# 闸门③跳过的测试：在 GitHub runner 上没有权限跑，与 patch 无关。
#   TestUnshareNamespace（common/netns）：以新建 network namespace 的方式重新
#   拉起 /proc/self/exe，runner 不允许非特权进程建 user namespace，报
#   "operation not permitted"。
GATE_TEST_SKIP='^TestUnshareNamespace$'

gate_test() {
  [[ -z "${SKIP_GO_GATES:-}" ]] || { log "闸门③：已跳过"; return 0; }
  log "闸门③：go test（根模块，不含需要 Docker 的 test/ 子模块）"
  # 必须带上 release 的 LDFLAGS：其中的 -checklinkname=0 放行了
  # experimental/libbox/internal/oomprofile 对 runtime/pprof 内部符号的
  # //go:linkname 引用。Go 1.23 起链接器默认拒绝这种引用，不带它的话，
  # libbox 与 boxdd 的测试二进制在任何基点上都链接失败，闸门③永远过不去。
  # 上游 Test CI 的标签含 with_wireguard，根模块的 endpoint 用例需要注册 WireGuard。
  resolve_run go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" \
    -ldflags "$(cat release/LDFLAGS)" -skip "$GATE_TEST_SKIP" ./...
}

# newly_touched <new_base> <prev_target> <cur_base>
# 相对上一版 patch 新触及的文件。仅作报告，不作闸门 —— 硬性限制文件集会误杀
# 「上游 API 变更导致 patch 必须适配新文件」这类合法解法。
# 调用方（review-pr.sh 的 pr_body）保证 prev_target 非空；该基点尚无上一版时
# 它根本不会调用本函数。
newly_touched() {
  local new_base=$1 prev_target=$2 cur_base=$3
  comm -13 \
    <(git diff --name-only "$cur_base..$prev_target" | sort) \
    <(git diff --name-only "$new_base..HEAD"        | sort)
}

# resolve_conflicts <cur_base> <new_base>
resolve_conflicts() {
  local cur=$1 new=$2 guard=0 orig patch next_patch

  # 守卫：workflow 按 steps.rebase.outcome == 'failure' 分派到这里，但 rebase.sh
  # 也会因为非冲突原因（git describe 找不到 tag、git checkout 失败等）在 set -e
  # 下以 exit 1 收场，此时 outcome 同样是 failure，而 rebase-merge 根本不存在。
  # 少了这道守卫，下面的 while 循环一轮不跑，三道闸门在一棵完全没 rebase 过的树上
  # 通过，把未变基的旧分支当成「解决成功」的结果继续往下推。
  [[ -d "$(git rev-parse --git-path rebase-merge)" ]] || die "没有进行中的 rebase，拒绝继续"

  # 立刻把 ORIG_HEAD 存成字面 SHA，而不是在闸门失败时才去读这个引用。
  # ORIG_HEAD 是全局状态，本地工具执行任何一次
  # git reset（哪怕只是想撤销自己刚刚的暂存、完全合法的操作）都会顺手把它
  # 重写成当时的 HEAD——而循环期间 HEAD 站在新基点上，那不是我们想回退到的
  # 提交。用一份在循环开始前就固定下来的 SHA，不管期间发生什么都不受影响。
  orig=$(git rev-parse ORIG_HEAD)

  while [[ -d "$(git rev-parse --git-path rebase-merge)" ]]; do
    (( ++guard <= 50 )) || { git rebase --abort; die "冲突轮次超过 50，放弃"; }

    patch=$(git rev-parse --verify REBASE_HEAD)
    if ! build_prompt "$cur" "$new" "$orig" \
         | resolve_run pi --print --no-session --no-approve --model openai/gpt-6.2-sol \
             --thinking medium >> "$RESOLVE_LOG"; then
      git rebase --abort
      log "Pi 调用失败"
      return 1
    fi

    # git add -A 前把工作树状态记进日志：它会把模型留下的任何未跟踪文件一并
    # 收拢进 patch 提交，三道闸门都不检查文件清单，这份快照是唯一能让审查者
    # （见 review-pr.sh 的 pr_body，超长报告作为 Actions 产物保存）事后看出「这次
    # 解决顺手带了什么」的地方。
    {
      printf '\n### git status（git add -A 前）\n\n```\n'
      git status --porcelain -uall
      printf '```\n'
    } >> "$RESOLVE_LOG"
    git add -A
    if ! GIT_EDITOR=true git rebase --continue; then
      # 下一条 patch 再次冲突时 Git 也返回非零。只有提交已推进且 index 有
      # 未合并条目，才交给 Pi 下一轮，其余错误继续走回退。
      if next_patch=$(git rev-parse --verify -q REBASE_HEAD) && [[ "$next_patch" != "$patch" ]] &&
         [[ -n "$(git diff --name-only --diff-filter=U)" ]]; then
        continue
      fi
      git rebase --abort
      log "rebase --continue 失败"
      return 1
    fi
  done

  if ! gate_markers || ! gate_build || ! gate_test; then
    # 闸门跑在 rebase 收尾之后，此时已不在 rebase 现场，abort 无从谈起。
    # 回退到循环开始前固定下来的字面 SHA（$orig），不再现读 ORIG_HEAD ——
    # 那个引用可能已经被 Pi 期间跑的 git reset 覆写。
    log "闸门未通过，回退到 ${orig}"
    git reset --hard "$orig"
    return 1
  fi
  return 0
}

if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  resolve_conflicts "$@"
fi
