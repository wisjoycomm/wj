#!/usr/bin/env bash
# ======================================================================
#  GO CONG CU DONG LENH (macOS / Linux)
#   - Luon xoa cau hinh da them (khoi wisjoy trong ~/.bashrc, ~/.zshrc; git delta)
#   - Phan mem: chi go nhom ban chon
#  Chay:  bash uninstall.sh      Khong hoi:  WJ_GROUPS="2 4" bash uninstall.sh
# ======================================================================
set -u
MARK_A='# >>> wisjoy-cli >>>'
MARK_B='# <<< wisjoy-cli <<<'
OS=$(uname -s)
[ -x /opt/homebrew/bin/brew ] && eval "$(/opt/homebrew/bin/brew shellenv)"
[ -x /usr/local/bin/brew ] && eval "$(/usr/local/bin/brew shellenv)"
say()  { printf '\n\033[36m>> %s\033[0m\n' "$*"; }
has()  { command -v "$1" >/dev/null 2>&1; }
ask()  {
    local v="${2:-}" a=""
    if [ -n "$v" ] && [ -n "${!v:-}" ]; then printf '%s' "${!v}"; return; fi
    if [ -r /dev/tty ] && { true </dev/tty; } 2>/dev/null; then read -r -p "$1" a </dev/tty || a=""; fi
    printf '%s' "$a"
}
PM=""
if [ "$OS" = "Darwin" ]; then PM=brew
elif has apt-get; then PM=apt
elif has dnf; then PM=dnf
elif has pacman; then PM=pacman
elif has zypper; then PM=zypper
fi
SUDO=""
if [ "$(id -u)" -ne 0 ]; then has sudo && SUDO="sudo"; fi

echo
printf '\033[36m  GO CONG CU DONG LENH (%s)\033[0m\n' "$OS"

DO_CONFIG=1
[ "${WJ_CONFIGURE:-1}" = "0" ] && DO_CONFIG=0
if [ "$DO_CONFIG" = "1" ]; then
    say "Xoa cau hinh da them (giu nguyen phan ban tu viet)"
    for f in "$HOME/.bashrc" "$HOME/.zshrc"; do
        [ -f "$f" ] && grep -qF "$MARK_A" "$f" || continue
        cp "$f" "$f.bak-wisjoy"
        tmp=$(mktemp)
        awk -v a="$MARK_A" -v b="$MARK_B" '$0==a{skip=1;next} $0==b{skip=0;next} !skip' "$f" > "$tmp"
        printf '%s\n' "$(cat "$tmp")" > "$f"; rm -f "$tmp"
        echo "   $f"
    done
    rm -rf "$HOME/.local/share/wisjoy-fzf"
    if has git && [ "$(git config --global core.pager)" = "delta" ]; then
        git config --global --unset core.pager
        git config --global --unset interactive.diffFilter
        git config --global --unset delta.navigate
        echo "   Git: bo delta, tro ve diff mac dinh"
    fi
fi

# key | nhom | ten | lenh | brew | apt | dnf | pacman | zypper | file cai tay can xoa (trong $HOME)
PKGS='
starship|1|Starship|starship|starship|-|-|starship|starship|.local/bin/starship
nerd-font|1|Font JetBrainsMono Nerd|-|cask:font-jetbrains-mono-nerd-font|-|-|ttf-jetbrains-mono-nerd|-|.local/share/fonts/JetBrainsMonoNerd
fzf|1|fzf|fzf|fzf|fzf|fzf|fzf|fzf|-
zoxide|1|zoxide|zoxide|zoxide|zoxide|zoxide|zoxide|zoxide|.local/bin/zoxide
zsh-autosuggestions|1|zsh goi y lenh|-|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|zsh-autosuggestions|-
zsh-syntax-highlighting|1|zsh to mau lenh|-|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|zsh-syntax-highlighting|-
rg|2|ripgrep|rg|ripgrep|ripgrep|ripgrep|ripgrep|ripgrep|-
fd|2|fd|fd|fd|fd-find|fd-find|fd|fd|-
bat|2|bat|bat|bat|bat|bat|bat|bat|-
eza|2|eza|eza|eza|eza|eza|eza|eza|.local/bin/eza
jq|2|jq|jq|jq|jq|jq|jq|jq|-
lazygit|2|lazygit|lazygit|lazygit|lazygit|-|lazygit|lazygit|.local/bin/lazygit
delta|2|delta|delta|git-delta|git-delta|git-delta|git-delta|git-delta|-
btop|2|btop|btop|btop|btop|btop|btop|btop|-
gh|2|GitHub CLI|gh|gh|gh|gh|github-cli|gh|-
fnm|3|fnm|fnm|fnm|-|-|fnm|-|.local/share/fnm
uv|3|uv|uv|uv|-|-|uv|-|.local/bin/uv .local/bin/uvx
nvim|3|Neovim|nvim|neovim|neovim|neovim|neovim|neovim|-
antigravity-ide|3|Antigravity IDE|antigravity-ide|cask:antigravity-ide|-|-|-|-|-
claude|4|Claude Code|claude|cask:claude-code|-|-|-|-|.local/bin/claude .local/share/claude
codex|4|Codex CLI|codex|cask:codex|-|-|-|-|.local/bin/codex
agy|4|Antigravity CLI|agy|cask:antigravity-cli|-|-|-|-|.local/bin/agy
'
SEL_KEYS=""
SEL_GROUPS=""
if [ -n "${WJ_ITEMS:-}" ]; then
    if [ "$WJ_ITEMS" != "none" ]; then
        SEL_KEYS=" $(printf '%s' "$WJ_ITEMS" | tr ',;' '  ' | tr '[:upper:]' '[:lower:]') "
    fi
elif [ -n "${WJ_GROUPS:-}" ]; then
    SEL_GROUPS=$(printf '%s' "$WJ_GROUPS" | tr -c '1234' ' ')
else
    echo
    echo "  Go luon phan mem? Chon so (vd: 1 4 8), Enter = KHONG go gi:"
    idx=0
    KEYS_LIST=""
    while IFS='|' read -r key g name _cmd _pb _pa _pd _pp _pz _files; do
        [ -n "$key" ] || continue
        idx=$((idx + 1))
        printf '   %2d. %s\n' "$idx" "$name"
        KEYS_LIST="${KEYS_LIST}${idx}:${key}"$'\n'
    done <<EOF
$PKGS
EOF
    PICK=$(ask '  Chon so (Enter = khong go phan mem): ' "")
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
    done
fi

if [ -n "$(printf '%s' "$SEL_KEYS" | tr -d ' ')" ] || [ -n "$(printf '%s' "$SEL_GROUPS" | tr -d ' ')" ]; then
    while IFS='|' read -r key g name _cmd pb pa pd pp pz files; do
        [ -n "$key" ] || continue
        matched=0
        if [ -n "$SEL_KEYS" ]; then
            case "$SEL_KEYS" in *" $key "*) matched=1 ;; esac
        elif [ -n "$SEL_GROUPS" ]; then
            case " $SEL_GROUPS " in *" $g "*) matched=1 ;; esac
        fi
        [ "$matched" = "1" ] || continue
        echo "   Go $name"
        case "$PM" in brew) p="$pb" ;; apt) p="$pa" ;; dnf) p="$pd" ;; pacman) p="$pp" ;; zypper) p="$pz" ;; *) p="-" ;; esac
        if [ "$p" != "-" ]; then
            case "$PM" in
                brew)   if [ "${p#cask:}" != "$p" ]; then brew uninstall --cask "${p#cask:}" >/dev/null 2>&1; else brew uninstall "$p" >/dev/null 2>&1; fi ;;
                apt)    $SUDO apt-get remove -y -qq "$p" >/dev/null 2>&1 ;;
                dnf)    $SUDO dnf remove -y -q "$p" >/dev/null 2>&1 ;;
                pacman) $SUDO pacman -R --noconfirm "$p" >/dev/null 2>&1 ;;
                zypper) $SUDO zypper -n remove "$p" >/dev/null 2>&1 ;;
            esac
        fi
        if [ "$files" != "-" ]; then for x in $files; do rm -rf "${HOME:?}/$x"; done; fi
    done <<EOF
$PKGS
EOF
    has fc-cache && fc-cache -f >/dev/null 2>&1
fi
say "XONG. Mo cua so terminal moi de thay thay doi."
echo "  Ban sao file cau hinh cu: ~/.bashrc.bak-wisjoy, ~/.zshrc.bak-wisjoy"
exit 0
