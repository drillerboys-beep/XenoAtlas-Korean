#!/bin/bash
# 스팀덱·리눅스 준비 (데스크톱 모드 Konsole 에서:  bash 스팀덱_준비.sh )
#  - 리눅스 전용판 XenoAtlas: 한국어 패치를 설치합니다.
#  - 윈도우판(Proton): 한국어 패치를 설치(이미 있으면 맞춰 고침)하고, 스팀 「시작 옵션」에 붙여 넣을 줄을 알려 줍니다.
D="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
P="$D/xenoatlas-ko-patch-linux"
if [ ! -f "$P" ]; then
  echo "xenoatlas-ko-patch-linux 파일이 이 폴더에 없습니다. XenoAtlas-Korean 폴더째 옮겨 주세요."; exit 1
fi
chmod +x "$P" || { echo "실행 권한을 주지 못했습니다: $P"; exit 1; }
G="$(dirname "$D")"
if [ -f "$G/XenoAtlas.x86_64" ] && [ -f "$G/XenoAtlas.pck" ]; then
  exec "$P" "$G"
fi
if [ ! -f "$G/XenoAtlas.exe" ]; then
  echo "이 XenoAtlas-Korean 폴더를 XenoAtlas 폴더(XenoAtlas.exe 가 있는 곳) 안에 넣고 다시 실행하세요."; exit 1
fi
"$P" --install --yes --no-pause "$G" || { echo; echo "설치가 끝나지 않았습니다. 위에 나온 안내대로 한 뒤 다시 실행하세요."; exit 1; }
LINE="\"$P\" --wrap %command%"
if command -v wl-copy >/dev/null 2>&1; then printf '%s' "$LINE" | wl-copy 2>/dev/null && COPIED=1
elif command -v xclip >/dev/null 2>&1; then printf '%s' "$LINE" | xclip -selection clipboard 2>/dev/null && COPIED=1
fi
echo
echo "준비됐습니다. 스팀에서 이렇게 하세요."
echo "  1) 비 Steam 게임 추가 → $G/XenoAtlas_ko.exe"
echo "  2) 속성 → 호환성 → Proton Experimental"
echo "  3) 속성 → 시작 옵션에 아래 한 줄을 붙여 넣기${COPIED:+ (클립보드에 복사해 두었습니다)}"
echo
echo "$LINE"
echo
