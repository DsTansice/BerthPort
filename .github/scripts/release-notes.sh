#!/usr/bin/env bash
# 根据上一个版本 tag 到当前 tag 之间的提交生成发布说明（Markdown），输出到标准输出。
# 提交信息格式为「类型: 标题」加「- 要点」列表正文，按类型分组，正文要点作为子项。
# 用法：release-notes.sh <tag> [owner/repo]
set -euo pipefail

tag="${1:?用法：release-notes.sh <tag> [owner/repo]}"
repo="${2:-${GITHUB_REPOSITORY:-}}"

# 上一个版本 tag；首个版本时为空，包含 tag 之前的全部提交
prev="$(git describe --tags --abbrev=0 --match 'v*' "${tag}^" 2>/dev/null || true)"
range="${tag}"
if [ -n "${prev}" ]; then
  range="${prev}..${tag}"
fi

feat=""
fix=""
perf=""
docs=""
build=""
test=""
other=""

# 字段以 0x1f 分隔，提交以 0x1e 结尾
while IFS=$'\x1f' read -r -d $'\x1e' sha subject body; do
  sha="${sha#$'\n'}"
  type=""
  title="${subject}"
  if [[ "${subject}" =~ ^([a-z]+)(\([^\)]*\))?!?:[[:space:]]*(.+)$ ]]; then
    type="${BASH_REMATCH[1]}"
    title="${BASH_REMATCH[3]}"
  fi

  short="${sha:0:7}"
  ref="\`${short}\`"
  if [ -n "${repo}" ]; then
    ref="[\`${short}\`](https://github.com/${repo}/commit/${sha})"
  fi
  entry="- ${title}（${ref}）"$'\n'

  # 正文中的「- 」要点作为子项，忽略署名等其他行
  while IFS= read -r line; do
    case "${line}" in
      "- "*) entry+="  ${line}"$'\n' ;;
    esac
  done <<< "${body}"

  case "${type}" in
    feat) feat+="${entry}" ;;
    fix) fix+="${entry}" ;;
    perf | refactor | style) perf+="${entry}" ;;
    docs) docs+="${entry}" ;;
    ci | build | chore) build+="${entry}" ;;
    test) test+="${entry}" ;;
    *) other+="${entry}" ;;
  esac
done < <(git log --no-merges --format='%H%x1f%s%x1f%b%x1e' "${range}")

section() {
  if [ -n "$2" ]; then
    printf '### %s\n\n%s\n' "$1" "$2"
  fi
}

printf '## 变更内容\n\n'
section "新功能" "${feat}"
section "问题修复" "${fix}"
section "优化与重构" "${perf}"
section "文档" "${docs}"
section "测试" "${test}"
section "构建与发布" "${build}"
section "其他" "${other}"

if [ -n "${prev}" ] && [ -n "${repo}" ]; then
  printf '**完整变更**：[%s...%s](https://github.com/%s/compare/%s...%s)\n' "${prev}" "${tag}" "${repo}" "${prev}" "${tag}"
elif [ -z "${prev}" ]; then
  printf '首个版本。\n'
fi
