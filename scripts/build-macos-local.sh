#!/usr/bin/env bash
# 按 GitHub 最新语义化 tag（或手动指定）版本，构建本机 macOS .app（跳过 DMG / 安装包 / 公证）。
set -euo pipefail

GITHUB_REPO="${GITHUB_REPO:-KevinXC5/plume}"
VERSION_PKG="github.com/KevinXC5/plume/internal/version"

usage() {
	cat <<'EOF'
Usage: scripts/build-macos-local.sh [options] [-- mygo build 额外参数…]

从 origin 同步 tag，取最新 v*.*.* 作为版本（可用 --tag 或 TAG 覆盖），
对齐 CI：MYGO_LDFLAGS 注入 internal/version，并为 mygo build 传入 -version。

Options:
  --no-fetch     不执行 git fetch --tags origin
  --no-install   构建后不安装到 /Applications（或 ~/Applications）
  --no-open      安装后不要 open 启动应用
  --tag TAG      使用指定 tag（如 v0.1.20），不再取最新 tag
  -h, --help     显示本说明

Environment:
  TAG              同 --tag
  GITHUB_REPO      ldflags 中的 GithubRepo（默认 KevinXC5/plume）
  PLUME_INSTALL_DIR  指定安装目录（默认 /Applications，无写权限时用 ~/Applications）
  PLUME_NO_OPEN      非空时等同 --no-open

产物目录见 mygo.json 的 out（默认 dist/darwin-<arch>/Plume.app）。
构建成功后默认将 Plume.app 安装到 Applications（逻辑对齐 dist 内 install.sh）。

OAuth（Outlook / Gmail 浏览器登录）：
  构建前在仓库 resources/ 下放置 oauth-outlook.json、oauth-google.json
  （可参考 oauth-outlook.json.example；勿提交真实 client_id 到 git）。
  mygo build 会将其复制到 Plume.app/Contents/Resources/，分发给其他用户时无需再改配置。
EOF
}

bundle_name='Plume.app'
bundle_id='com.kevinxc.plume'

bundle_identifier() {
	/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$1/Contents/Info.plist" 2>/dev/null || true
}

app_install_folder() {
	local dir
	if [[ -n "${PLUME_INSTALL_DIR:-}" ]]; then
		echo "$PLUME_INSTALL_DIR"
		return
	fi
	for dir in /Applications "$HOME/Applications"; do
		if [[ -d "$dir/$bundle_name" ]] && [[ "$(bundle_identifier "$dir/$bundle_name")" == "$bundle_id" ]]; then
			echo "$dir"
			return
		fi
	done
	if [[ -w /Applications ]]; then
		echo /Applications
	else
		echo "$HOME/Applications"
	fi
}

quit_plume_if_running() {
	local i=0
	[[ "$(osascript -e "application id \"$bundle_id\" is running" </dev/null 2>/dev/null || true)" == true ]] || return 0
	echo "→ 退出正在运行的 Plume"
	osascript -e "tell application id \"$bundle_id\" to quit" </dev/null >/dev/null 2>&1 || true
	while [[ "$(osascript -e "application id \"$bundle_id\" is running" </dev/null 2>/dev/null || true)" == true ]]; do
		i=$((i + 1))
		[[ "$i" -le 60 ]] || {
			echo "error: Plume 仍在运行，请先退出后重试" >&2
			exit 1
		}
		sleep 1
	done
}

install_built_app() {
	local src="$1"
	local no_open="${2:-0}"
	local dir app staging

	[[ "$(uname -s)" == Darwin ]] || {
		echo "→ 非 macOS，跳过安装"
		return
	}
	[[ -d "$src/Contents/MacOS" ]] || {
		echo "error: 未找到构建产物: $src" >&2
		exit 1
	}
	[[ "$(bundle_identifier "$src")" == "$bundle_id" ]] || {
		echo "error: $src 不是 Plume（bundle id 不匹配）" >&2
		exit 1
	}

	dir="$(app_install_folder)"
	app="$dir/$bundle_name"
	if [[ -e "$app" ]] && [[ "$(bundle_identifier "$app")" != "$bundle_id" ]]; then
		echo "error: $app 已是其他应用，拒绝覆盖" >&2
		exit 1
	fi
	[[ -w "$dir" ]] || mkdir -p "$dir"
	[[ -w "$dir" ]] || {
		echo "error: 无法写入 $dir" >&2
		exit 1
	}

	quit_plume_if_running
	echo "→ 安装到 $app"

	staging="$dir/.$bundle_name.install.$$"
	rm -rf "$staging"
	mkdir -p "$staging"
	cp -cR "$src" "$staging/$bundle_name" || cp -R "$src" "$staging/$bundle_name"

	if [[ -e "$app" ]]; then
		mv "$app" "$staging/previous.app" || {
			echo "error: 无法替换已安装的 $app" >&2
			rm -rf "$staging"
			exit 1
		}
		if ! mv "$staging/$bundle_name" "$app"; then
			mv "$staging/previous.app" "$app" 2>/dev/null || true
			rm -rf "$staging"
			echo "error: 无法将新版本放入 $app" >&2
			exit 1
		fi
		rm -rf "$staging/previous.app"
	else
		mv "$staging/$bundle_name" "$app" || {
			rm -rf "$staging"
			echo "error: 无法安装到 $app" >&2
			exit 1
		}
	fi
	rm -rf "$staging"

	if [[ "$no_open" -eq 0 ]]; then
		open "$app" </dev/null >/dev/null 2>&1 || echo "warning: 无法自动打开 $app" >&2
	fi
	echo "✓ 已安装 Plume → $app"
}

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$repo_root"

fetch_tags=1
tag=""
do_install=1
no_open=0
if [[ -n "${PLUME_NO_OPEN:-}" ]]; then
	no_open=1
fi

while [[ $# -gt 0 ]]; do
	case "$1" in
	-h | --help)
		usage
		exit 0
		;;
	--no-fetch)
		fetch_tags=0
		shift
		;;
	--no-install)
		do_install=0
		shift
		;;
	--no-open)
		no_open=1
		shift
		;;
	--tag)
		shift
		[[ $# -gt 0 ]] || {
			echo "error: --tag 需要参数" >&2
			exit 1
		}
		tag="$1"
		shift
		;;
	--)
		shift
		break
		;;
	-*)
		echo "error: 未知选项: $1" >&2
		usage >&2
		exit 1
		;;
	*)
		break
		;;
	esac
done

tag="${tag:-${TAG:-}}"

if [[ "$fetch_tags" -eq 1 ]]; then
	echo "→ git fetch --tags origin"
	git fetch --tags origin
fi

if [[ -z "$tag" ]]; then
	tag="$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | head -n 1)"
fi

if [[ -z "$tag" ]]; then
	echo "error: 未找到 v*.*.* tag；请先 git fetch --tags，或用 --tag / TAG= 指定" >&2
	exit 1
fi

if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	echo "error: tag 应为 vMAJOR.MINOR.PATCH，当前: $tag" >&2
	exit 1
fi

commit="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
build_date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

mygo_ldflags="-X ${VERSION_PKG}.Version=${tag} \
 -X ${VERSION_PKG}.Commit=${commit} \
 -X ${VERSION_PKG}.BuildDate=${build_date} \
 -X ${VERSION_PKG}.GithubRepo=${GITHUB_REPO}"

echo "→ 版本 tag=${tag} commit=${commit}（二进制为当前 HEAD，未必是该 tag 的提交）"
for oauth_file in oauth-outlook.json oauth-google.json; do
	oauth_path="$repo_root/resources/$oauth_file"
	if [[ -f "$oauth_path" ]]; then
		echo "→ OAuth 将打进 .app: resources/$oauth_file"
	else
		echo "warning: 未找到 resources/$oauth_file，构建产物中 OAuth 需用户自行配置或设环境变量" >&2
	fi
done
echo "→ CGO_ENABLED=0 go tool mygo build -version ${tag} -skip-dmg -skip-installer -skip-notarize $*"

export CGO_ENABLED=0
export MYGO_LDFLAGS="$mygo_ldflags"
go tool mygo build -version "$tag" -skip-dmg -skip-installer -skip-notarize "$@"

if [[ "$do_install" -eq 0 ]]; then
	exit 0
fi

dist_arch=darwin-arm64
case "$(uname -m)" in
arm64) dist_arch=darwin-arm64 ;;
x86_64) dist_arch=darwin-amd64 ;;
esac
if [[ "$dist_arch" == darwin-amd64 ]] && [[ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" == 1 ]]; then
	dist_arch=darwin-arm64
fi

built_app="$repo_root/dist/$dist_arch/$bundle_name"
if [[ -f "$built_app/Contents/Resources/oauth-outlook.json" ]]; then
	echo "✓ 已内置 Outlook OAuth → Contents/Resources/oauth-outlook.json"
fi
install_built_app "$built_app" "$no_open"