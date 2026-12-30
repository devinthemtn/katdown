#!/usr/bin/env bash
# Runs the Windows katdown.exe from WSL, turning file arguments into Windows
# paths. wails3 task install-windows fills in the exe path.
exe='@EXE@'
args=()
foreground=
fail() {
  echo "katdown-win: $1" >&2
  exit 1
}
for a in "$@"; do
  if [[ -d "$a" ]]; then
    fail "$a is a folder"
  elif [[ -e "$a" ]]; then
    args+=("$(wslpath -w "$(realpath "$a")")")
  elif [[ "$a" =~ ^([A-Za-z]:|\\\\) ]]; then # already a Windows path
    [[ -f "$(wslpath -u "$a" 2>/dev/null)" ]] || fail "$a: no such file"
    args+=("$a")
  elif [[ "$a" != -* ]]; then
    # katdown.exe would say so too, but its output is dropped below.
    fail "$a: no such file"
  else
    args+=("$a")
    # Any flag but -html and -scripts (-version, -makeconfig, -h, a typo, ...) prints
    # something and exits instead of opening a window.
    case "$a" in
      -html | --html | -html=* | --html=* | -scripts | --scripts | -scripts=* | --scripts=*) ;;
      -*) foreground=1 ;;
    esac
  fi
done
if [[ -n $foreground ]]; then
  exec "$exe" "${args[@]}"
fi
# Detached, so the shell isn't held while the window is open.
nohup "$exe" "${args[@]}" >/dev/null 2>&1 &
disown 2>/dev/null || true # it may have exited already
