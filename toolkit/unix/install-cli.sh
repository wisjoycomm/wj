#!/usr/bin/env bash
# ======================================================================
#  CAI CONG CU DONG LENH cho macOS va Linux (bash / zsh)
#   - Chon nhom: terminal dep, tim kiem/xem file, lap trinh backend, coding agent
#   - macOS: Homebrew | Linux: apt / dnf / pacman / zypper, thieu thi tai ban chinh thuc
#   - Bo qua phan mem da co, chay lai bao nhieu lan cung duoc
#   - Cau hinh nam trong 1 khoi co danh dau o ~/.zshrc / ~/.bashrc
#  Chay:  bash setup.sh        (go: bash uninstall.sh)
#  Khong hoi gi:  WJ_GROUPS="1 2 4" WJ_DOCKER=n bash setup.sh
# ======================================================================
set -u
set -o pipefail   # loi tai file (curl) thi bao loi, khong bao OK nham

MARK_A='# >>> wisjoy-cli >>>'
MARK_B='# <<< wisjoy-cli <<<'
OS=$(uname -s)
ARCH=$(uname -m)
BIN="$HOME/.local/bin"
mkdir -p "$BIN"
export PATH="$BIN:$HOME/.local/share/fnm:$PATH"
[ -x /opt/homebrew/bin/brew ] && eval "$(/opt/homebrew/bin/brew shellenv)"
[ -x /usr/local/bin/brew ] && eval "$(/usr/local/bin/brew shellenv)"

say()  { printf '\n\033[36m>> %s\033[0m\n' "$*"; }
ok()   { printf '\033[32m%s\033[0m\n' "$*"; }
warn() { printf '\033[33m%s\033[0m\n' "$*"; }
has()  { command -v "$1" >/dev/null 2>&1; }
ask()  { # ask "cau hoi" "bien moi truong de tra loi san"
    local v="${2:-}" a=""
    if [ -n "$v" ] && [ -n "${!v:-}" ]; then printf '%s' "${!v}"; return; fi
    if [ -r /dev/tty ] && { true </dev/tty; } 2>/dev/null; then read -r -p "$1" a </dev/tty || a=""; fi
    printf '%s' "$a"
}
RESULTS=""
note() { RESULTS="${RESULTS}$(printf '   %-26s %s' "$1" "$2")"$'\n'; }

# ---------------- Trinh quan ly goi ----------------
PM=""
if [ "$OS" = "Darwin" ]; then PM=brew
elif has apt-get; then PM=apt
elif has dnf; then PM=dnf
elif has pacman; then PM=pacman
elif has zypper; then PM=zypper
fi
SUDO=""
if [ "$(id -u)" -ne 0 ]; then has sudo && SUDO="sudo"; fi

PM_READY=0
pm_prepare() {
    [ "$PM_READY" = 1 ] && return 0
    PM_READY=1
    case "$PM" in
        brew)
            if ! has brew; then
                say "Cai Homebrew (se hoi mat khau may Mac)"
                /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
                [ -x /opt/homebrew/bin/brew ] && eval "$(/opt/homebrew/bin/brew shellenv)"
                [ -x /usr/local/bin/brew ] && eval "$(/usr/local/bin/brew shellenv)"
            fi ;;
        apt)    $SUDO apt-get update -qq >/dev/null 2>&1
                $SUDO apt-get install -y -qq curl ca-certificates unzip tar xz-utils fontconfig >/dev/null 2>&1 ;;
        dnf)    $SUDO dnf install -y -q curl ca-certificates unzip tar xz fontconfig >/dev/null 2>&1 ;;
        pacman) $SUDO pacman -Sy --needed --noconfirm curl ca-certificates unzip tar xz fontconfig >/dev/null 2>&1 ;;
        zypper) $SUDO zypper -n install curl ca-certificates unzip tar xz fontconfig >/dev/null 2>&1 ;;
    esac
}
pm_install() { # pm_install goi   (goi "cask:ten" = brew cask)
    local p="$1"
    [ -z "$p" ] || [ "$p" = "-" ] && return 1
    case "$PM" in
        brew)   if [ "${p#cask:}" != "$p" ]; then brew install --cask "${p#cask:}" >/dev/null 2>&1; else brew install "$p" >/dev/null 2>&1; fi ;;
        apt)    $SUDO apt-get install -y -qq "$p" >/dev/null 2>&1 ;;
        dnf)    $SUDO dnf install -y -q "$p" >/dev/null 2>&1 ;;
        pacman) $SUDO pacman -S --needed --noconfirm "$p" >/dev/null 2>&1 ;;
        zypper) $SUDO zypper -n install "$p" >/dev/null 2>&1 ;;
        *)      return 1 ;;
    esac
}

# ---------------- Cai tu trang chinh thuc (khi kho goi khong co) ----------------
lin_arch() { case "$ARCH" in x86_64|amd64) echo x86_64 ;; aarch64|arm64) echo aarch64 ;; *) echo "$ARCH" ;; esac; }
fb_starship() { curl -fsSL https://starship.rs/install.sh | sh -s -- -y -b "$BIN" >/dev/null 2>&1; }
fb_zoxide()   { curl -fsSL https://raw.githubusercontent.com/ajeetdsouza/zoxide/main/install.sh | sh >/dev/null 2>&1; }
fb_eza() {
    [ "$OS" = "Linux" ] || return 1
    curl -fsSL "https://github.com/eza-community/eza/releases/latest/download/eza_$(lin_arch)-unknown-linux-gnu.tar.gz" | tar xz -C "$BIN" 2>/dev/null
}
fb_lazygit() {
    [ "$OS" = "Linux" ] || return 1
    local v a
    v=$(curl -fsSL https://api.github.com/repos/jesseduffield/lazygit/releases/latest 2>/dev/null | sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p' | head -1)
    [ -z "$v" ] && v=$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/jesseduffield/lazygit/releases/latest 2>/dev/null | sed 's#.*/v##')
    a=$(lin_arch); [ "$a" = "aarch64" ] && a=arm64
    [ -n "$v" ] && curl -fsSL "https://github.com/jesseduffield/lazygit/releases/download/v${v}/lazygit_${v}_Linux_${a}.tar.gz" | tar xz -C "$BIN" lazygit 2>/dev/null
}
fb_fnm() { curl -fsSL https://fnm.vercel.app/install | bash -s -- --skip-shell --install-dir "$HOME/.local/share/fnm" >/dev/null 2>&1; }
fb_uv()  { curl -LsSf https://astral.sh/uv/install.sh | env UV_NO_MODIFY_PATH=1 sh >/dev/null 2>&1; }
fb_font() {
    [ "$OS" = "Linux" ] || return 1
    has fc-cache || return 1
    local d="$HOME/.local/share/fonts/JetBrainsMonoNerd"
    mkdir -p "$d"
    curl -fsSL https://github.com/ryanoasis/nerd-fonts/releases/latest/download/JetBrainsMono.tar.xz | tar xJ -C "$d" 2>/dev/null && fc-cache -f >/dev/null 2>&1
}
MANUAL=""
fb_agide() { MANUAL="antigravity.google/download"; return 3; }   # 3 = can tai tay
fb_docker() {
    [ "$OS" = "Linux" ] || return 1
    curl -fsSL https://get.docker.com | $SUDO sh >/dev/null 2>&1 || return 1
    [ "$(id -u)" -ne 0 ] && $SUDO usermod -aG docker "$USER" 2>/dev/null
    return 0
}
fb_claude() { curl -fsSL https://claude.ai/install.sh | bash >/dev/null 2>&1; }
fb_codex()  { curl -fsSL https://chatgpt.com/codex/install.sh | sh >/dev/null 2>&1; }
fb_agy()    { curl -fsSL https://antigravity.google/cli/install.sh | bash >/dev/null 2>&1; }

# ---------------- Kiem tra da co chua ----------------
font_ok() {
    ls "$HOME/Library/Fonts/"JetBrainsMonoNerdFont* >/dev/null 2>&1 && return 0
    has fc-list && fc-list 2>/dev/null | grep -qi "JetBrainsMono Nerd" && return 0
    return 1
}
ZSH_PLUG_DIRS="/opt/homebrew/share /usr/local/share /usr/share /usr/share/zsh/plugins"
zplug_ok() { local d; for d in $ZSH_PLUG_DIRS; do [ -f "$d/$1/$1.zsh" ] && return 0; done; return 1; }
is_ok() { # is_ok "lenh1 lenh2" | font | zplug:ten
    case "$1" in
        font) font_ok ;;
        zplug:*) zplug_ok "${1#zplug:}" ;;
        *) local c; for c in $1; do has "$c" && return 0; done; return 1 ;;
    esac
}

# ---------------- Danh sach ----------------
# key | nhom | ten | kiem tra | brew | apt | dnf | pacman | zypper | cai tay
PKGS='
starship|1|Starship (prompt dep)|starship|starship|-|-|starship|starship|fb_starship
nerd-font|1|Font JetBrainsMono Nerd|font|cask:font-jetbrains-mono-nerd-font|-|-|ttf-jetbrains-mono-nerd|-|fb_font
fzf|1|fzf (tim mo)|fzf|fzf|fzf|fzf|fzf|fzf|-
zoxide|1|zoxide (cd thong minh)|zoxide|zoxide|zoxide|zoxide|zoxide|zoxide|fb_zoxide
zsh-autosuggestions|1|zsh goi y lenh|zplug:zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|-
zsh-syntax-highlighting|1|zsh to mau lenh|zplug:zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|-
rg|2|ripgrep (rg)|rg|ripgrep|ripgrep|ripgrep|ripgrep|ripgrep|-
fd|2|fd|fd fdfind|fd|fd-find|fd-find|fd|fd|-
bat|2|bat|bat batcat|bat|bat|bat|bat|bat|-
eza|2|eza (ls dep)|eza|eza|eza|eza|eza|eza|fb_eza
jq|2|jq|jq|jq|jq|jq|jq|jq|-
lazygit|2|lazygit|lazygit|lazygit|lazygit|-|lazygit|lazygit|fb_lazygit
delta|2|delta (git diff dep)|delta|git-delta|git-delta|git-delta|git-delta|git-delta|-
btop|2|btop|btop|btop|btop|btop|btop|btop|-
gh|2|GitHub CLI (gh)|gh|gh|gh|gh|github-cli|gh|-
git|3|Git|git|git|git|git|git|git|-
fnm|3|fnm (Node.js)|fnm|fnm|-|-|fnm|-|fb_fnm
uv|3|uv (Python)|uv|uv|-|-|uv|-|fb_uv
nvim|3|Neovim|nvim|neovim|neovim|neovim|neovim|neovim|-
antigravity-ide|3|Antigravity IDE|antigravity-ide antigravity|cask:antigravity-ide|-|-|-|-|fb_agide
docker|3|Docker|docker|cask:docker-desktop|-|-|-|-|fb_docker
claude|4|Claude Code|claude|-|-|-|-|-|fb_claude
codex|4|Codex CLI|codex|cask:codex|-|-|-|-|fb_codex
agy|4|Antigravity CLI (agy)|agy|cask:antigravity-cli|-|-|-|-|fb_agy
'
G1='Terminal & giao dien'
G2='Tim kiem & xem file'
G3='Lap trinh'
G4='Coding agent'

# ======================================================================
#  CHON CONG CU (rieng tung muc qua WJ_ITEMS, hoac theo nhom qua WJ_GROUPS)
# ======================================================================
DO_CONFIG=1
[ "${WJ_CONFIGURE:-1}" = "0" ] && DO_CONFIG=0
EXPLICIT_ITEMS=0
SEL_KEYS=""
SEL_GROUPS=""

if [ -n "${WJ_ITEMS:-}" ]; then
    EXPLICIT_ITEMS=1
    if [ "$WJ_ITEMS" != "none" ]; then
        SEL_KEYS=" $(printf '%s' "$WJ_ITEMS" | tr ',;' '  ' | tr '[:upper:]' '[:lower:]') "
    fi
elif [ -n "${WJ_GROUPS:-}" ]; then
    SEL_GROUPS=$(printf '%s' "$WJ_GROUPS" | tr -c '1234' ' ')
    [ -z "$(printf '%s' "$SEL_GROUPS" | tr -d ' ')" ] && SEL_GROUPS="1 2 3 4"
    ok "  -> Cai nhom: $(echo $SEL_GROUPS)"
else
    echo
    printf '\033[36m  CAI CONG CU DONG LENH (%s, %s)\033[0m\n' "$OS" "${PM:-khong ro trinh quan ly goi}"
    idx=0
    last_g=""
    KEYS_LIST=""
    while IFS='|' read -r key pg name chk _pb _pa _pd _pp _pz _fb; do
        [ -n "$key" ] || continue
        idx=$((idx + 1))
        if [ "$pg" != "$last_g" ]; then
            last_g="$pg"
            eval "gt=\$G$pg"
            printf '\n  \033[33m-- %s --\033[0m\n' "$gt"
        fi
        st="[chua cai]"
        is_ok "$chk" && st="[da co]"
        printf '   %2d. %-26s %s\n' "$idx" "$name" "$st"
        KEYS_LIST="${KEYS_LIST}${idx}:${key}"$'\n'
    done <<EOF
$PKGS
EOF
    PICK=$(ask $'\n  Chon so (vd: 1 2 7, 1-6), all = tat ca, Enter = chi cau hinh shell, 0 = huy: ' "")
    trimmed=$(printf '%s' "$PICK" | tr -d '[:space:]')
    [ "$trimmed" = "0" ] && { echo "  Da huy, khong cai gi."; exit 0; }
    case "$(printf '%s' "$trimmed" | tr '[:upper:]' '[:lower:]')" in
        all|a|"*") SEL_GROUPS="1 2 3 4" ;;
        "") ;;
        *)
            EXPLICIT_ITEMS=1
            for tok in $(printf '%s' "$PICK" | tr ',;' '  '); do
                case "$tok" in
                    *-*)
                        lo="${tok%-*}"; hi="${tok#*-}"
                        n="$lo"
                        while [ "$n" -le "$hi" ] 2>/dev/null; do
                            k=$(printf '%s' "$KEYS_LIST" | awk -F: -v i="$n" '$1==i{print $2}')
                            [ -n "$k" ] && SEL_KEYS="$SEL_KEYS $k "
                            n=$((n + 1))
                        done ;;
                    *)
                        k=$(printf '%s' "$KEYS_LIST" | awk -F: -v i="$tok" '$1==i{print $2}')
                        [ -n "$k" ] && SEL_KEYS="$SEL_KEYS $k " ;;
                esac
            done ;;
    esac
fi

install_line() {
    local key="$1" g="$2" name="$3" chk="$4" pb="$5" pa="$6" pd="$7" pp="$8" pz="$9" fb="${10}" pkg=""
    if is_ok "$chk"; then note "$name" "da co"; return; fi
    if [ "$key" = "docker" ] && [ "$EXPLICIT_ITEMS" != "1" ]; then
        local a; a=$(ask "   Cai Docker? Nang (~1GB). (y/N) " WJ_DOCKER)
        case "$a" in y|Y|yes) ;; *) note "$name" "bo qua"; return ;; esac
    fi
    printf '   Cai %s ...' "$name"
    case "$PM" in brew) pkg="$pb" ;; apt) pkg="$pa" ;; dnf) pkg="$pd" ;; pacman) pkg="$pp" ;; zypper) pkg="$pz" ;; esac
    local done_ok=1
    if [ -n "$pkg" ] && [ "$pkg" != "-" ]; then pm_install "$pkg" && done_ok=0; fi
    hash -r 2>/dev/null
    local rc=0
    if ! is_ok "$chk" && [ "$fb" != "-" ]; then "$fb"; rc=$?; [ "$rc" = 0 ] && done_ok=0; fi
    hash -r 2>/dev/null
    if is_ok "$chk"; then ok " OK"; note "$name" "OK"
    elif [ "$done_ok" = 0 ]; then ok " OK (mo terminal moi de dung)"; note "$name" "OK, mo terminal moi"
    elif [ "$rc" = 3 ]; then warn " tu tai"; note "$name" "tu tai: $MANUAL"
    else printf '\033[31m LOI\033[0m\n'; note "$name" "loi"
    fi
}

WANT_ANY=0
[ -n "$(printf '%s' "$SEL_KEYS" | tr -d ' ')" ] && WANT_ANY=1
[ -n "$(printf '%s' "$SEL_GROUPS" | tr -d ' ')" ] && WANT_ANY=1
if [ "$WANT_ANY" = "1" ]; then
    pm_prepare
    LAST_G=""
    while IFS='|' read -r key pg name chk pb pa pd pp pz fb; do
        [ -n "$key" ] || continue
        matched=0
        if [ -n "$SEL_KEYS" ]; then
            case "$SEL_KEYS" in *" $key "*) matched=1 ;; esac
        elif [ -n "$SEL_GROUPS" ]; then
            case " $SEL_GROUPS " in *" $pg "*) matched=1 ;; esac
        fi
        [ "$matched" = "1" ] || continue
        if [ "$pg" != "$LAST_G" ]; then
            LAST_G="$pg"
            eval "gt=\$G$pg"
            say "Nhom $pg: $gt"
        fi
        install_line "$key" "$pg" "$name" "$chk" "$pb" "$pa" "$pd" "$pp" "$pz" "$fb"
    done <<EOF
$PKGS
EOF
    hash -r 2>/dev/null
fi

# ======================================================================
#  CAU HINH SHELL
# ======================================================================
read -r -d '' RC_BLOCK <<'RCEOF'
# Tao boi setup.sh. Chay lai se ghi de khoi nay; cau hinh rieng viet ngoai khoi.
if [ -n "${ZSH_VERSION:-}" ]; then _wj_sh=zsh; else _wj_sh=bash; fi
[ -x /opt/homebrew/bin/brew ] && eval "$(/opt/homebrew/bin/brew shellenv)"
[ -x /home/linuxbrew/.linuxbrew/bin/brew ] && eval "$(/home/linuxbrew/.linuxbrew/bin/brew shellenv)"
case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac
[ -d "$HOME/.local/share/fnm" ] && export PATH="$HOME/.local/share/fnm:$PATH"
_wj_has() { command -v "$1" >/dev/null 2>&1; }

_wj_has fnm      && eval "$(fnm env --use-on-cd --shell $_wj_sh)"
_wj_has starship && eval "$(starship init $_wj_sh)"
_wj_has zoxide   && eval "$(zoxide init $_wj_sh)"
if _wj_has fzf; then   # Ctrl+R tim lenh cu, Ctrl+T tim file
    if fzf --$_wj_sh >/dev/null 2>&1; then eval "$(fzf --$_wj_sh)"
    else for _f in "$HOME/.local/share/wisjoy-fzf/key-bindings.$_wj_sh" /usr/share/doc/fzf/examples/key-bindings.$_wj_sh /usr/share/fzf/key-bindings.$_wj_sh /usr/share/fzf/shell/key-bindings.$_wj_sh /opt/homebrew/opt/fzf/shell/key-bindings.$_wj_sh; do
        [ -f "$_f" ] && . "$_f" && break; done
    fi
fi
if [ "$_wj_sh" = zsh ]; then   # goi y lenh mo (mui ten phai de nhan) + to mau lenh
    for _p in zsh-autosuggestions zsh-syntax-highlighting; do
        for _d in /opt/homebrew/share /usr/local/share /usr/share /usr/share/zsh/plugins; do
            [ -f "$_d/$_p/$_p.zsh" ] && . "$_d/$_p/$_p.zsh" && break
        done
    done
fi

# ---- Xem file ----
_wj_has batcat && ! _wj_has bat && alias bat='batcat'
_wj_has fdfind && ! _wj_has fd && alias fd='fdfind'
if _wj_has eza; then
    alias ls='eza --icons --group-directories-first'
    alias ll='eza -la --icons --git --group-directories-first'
    alias lt='eza --tree --level=2 --icons --git-ignore'
else
    alias ll='ls -lah'
fi
alias ..='cd ..'
alias ...='cd ../..'
mkcd() { mkdir -p "$1" && cd "$1"; }
reload() { . "$HOME/.${_wj_sh}rc"; }

# ---- Git ----
alias g='git'
alias gs='git status -sb'
alias gd='git diff'
alias glog='git log --oneline --graph --decorate -20'
alias lg='lazygit'

# ---- Coding agent ----
alias cl='claude'
alias clr='claude --resume'
alias cx='codex'

tips() {
    cat <<'TIPS'

  XEM FILE       ls / ll / lt      danh sach, chi tiet + git, dang cay
                 bat file          xem file co to mau
  DI CHUYEN      z ten             nhay toi thu muc hay vao (vd: z proj)
                 zi                chon thu muc bang danh sach
                 .. / ... / mkcd   len 1 cap / 2 cap / tao va vao thu muc
  TIM KIEM       rg chu            tim chu trong toan bo code
                 fd ten            tim file theo ten
                 Ctrl+R / Ctrl+T   tim lenh cu / tim file (fzf)
                 mui ten phai      nhan goi y lenh mo (zsh)
  GIT            g / gs / gd       git / status gon / diff
                 glog / lg         lich su dang cay / lazygit
  AGENT          cl / clr          claude / mo lai phien cu
                 cx / agy          codex / antigravity
  KHAC           btop / jq / reload

TIPS
}
RCEOF

set_block() { # set_block file
    local f="$1" tmp
    [ -f "$f" ] && cp "$f" "$f.bak-wisjoy"
    touch "$f"
    tmp=$(mktemp)
    awk -v a="$MARK_A" -v b="$MARK_B" '$0==a{skip=1;next} $0==b{skip=0;next} !skip' "$f" > "$tmp"
    # bo dong trong thua o cuoi
    printf '%s\n' "$(cat "$tmp")" > "$f"
    [ -s "$f" ] && [ "$(tr -d '[:space:]' < "$f")" != "" ] && printf '\n' >> "$f"
    printf '%s\n%s\n%s\n' "$MARK_A" "$RC_BLOCK" "$MARK_B" >> "$f"
    rm -f "$tmp"
}

if [ "$DO_CONFIG" = "1" ]; then
    say "Cau hinh shell"
    RCS=""
    if [ "$OS" = "Darwin" ]; then RCS="$HOME/.zshrc"; [ -f "$HOME/.bashrc" ] && RCS="$RCS $HOME/.bashrc"
    else RCS="$HOME/.bashrc"; { has zsh || [ -f "$HOME/.zshrc" ]; } && RCS="$RCS $HOME/.zshrc"
    fi
    for f in $RCS; do set_block "$f"; echo "   $f"; done
    # macOS: bash dang nhap doc ~/.bash_profile, dam bao no goi ~/.bashrc
    if [ "$OS" = "Darwin" ] && [ -f "$HOME/.bashrc" ] && ! grep -q '.bashrc' "$HOME/.bash_profile" 2>/dev/null; then
        printf '\n[ -f ~/.bashrc ] && . ~/.bashrc\n' >> "$HOME/.bash_profile"
    fi

    # fzf ban cu (Ubuntu/Debian) khong co 'fzf --bash': tai file phim tat dung phien ban
    if has fzf && ! fzf --bash </dev/null >/dev/null 2>&1; then
        fv=$(fzf --version 2>/dev/null | awk '{print $1}')
        fd_="$HOME/.local/share/wisjoy-fzf"; mkdir -p "$fd_"
        for sh_ in bash zsh; do
            [ -f "/usr/share/doc/fzf/examples/key-bindings.$sh_" ] && continue
            for t in "$fv" "v$fv"; do
                curl -fsSL "https://raw.githubusercontent.com/junegunn/fzf/$t/shell/key-bindings.$sh_" -o "$fd_/key-bindings.$sh_" 2>/dev/null && break
                rm -f "$fd_/key-bindings.$sh_"
            done
        done
        echo "   fzf: phim tat Ctrl+R / Ctrl+T cho ban $fv"
    fi

    # Starship: cho quet thu muc lau hon (thu muc nhieu file -> canh bao scan_timeout)
    if has starship && [ ! -f "$HOME/.config/starship.toml" ]; then
        mkdir -p "$HOME/.config"
        printf '# Tao boi setup.sh\nscan_timeout = 200\ncommand_timeout = 1000\n' > "$HOME/.config/starship.toml"
        echo "   Starship: ~/.config/starship.toml"
    fi

    # Git
    if has git; then
        git config --global init.defaultBranch main
        if has delta; then
            git config --global core.pager delta
            git config --global interactive.diffFilter 'delta --color-only'
            git config --global delta.navigate true
            git config --global merge.conflictstyle zdiff3
        fi
        [ -z "$(git config --global user.name)" ] && { n=$(ask '   Ten hien thi cho git (Enter = bo qua): ' WJ_GIT_NAME); [ -n "$n" ] && git config --global user.name "$n"; }
        [ -z "$(git config --global user.email)" ] && { e=$(ask '   Email cho git (Enter = bo qua): ' WJ_GIT_EMAIL); [ -n "$e" ] && git config --global user.email "$e"; }
        echo "   Git: nhanh mac dinh main$(has delta && echo ' + diff bang delta')"
    fi

    # Node LTS qua fnm
    if has fnm; then
        if ! fnm list 2>/dev/null | grep -q 'v[0-9]'; then echo "   Node.js: cai ban LTS..."; fnm install --lts >/dev/null 2>&1; fi
        fnm default lts-latest >/dev/null 2>&1
        echo "   Node.js: $(fnm list 2>/dev/null | grep -o 'v[0-9][0-9.]*' | head -1) (fnm)"
    fi
fi

# ======================================================================
#  KET QUA
# ======================================================================
say "Ket qua"
printf '%s' "$RESULTS"
echo
ok "  Mo cua so terminal moi (hoac go: exec \$SHELL), roi go  tips  de xem cac lenh tat."
echo "  Nho doi font terminal sang 'JetBrainsMono Nerd Font' de hien icon."
echo "  Lan dau chay: claude / codex / agy se mo trinh duyet de dang nhap."
case "$RESULTS" in *" loi"*) warn "  Co phan cai loi: chay lai wj tools install cli."; exit 1 ;; esac
case " $SEL_GROUPS $SEL_KEYS " in *" 3 "*|*" docker "*) [ "$OS" = "Linux" ] && has docker && [ "$(id -u)" -ne 0 ] && echo "  Docker: dang xuat / dang nhap lai de dung docker khong can sudo." ;; esac
exit 0
