#!/bin/bash
# 제노기어스 아틀라스 한국어판 - 스팀덱 조작 템플릿 설치
# 스팀 「컨트롤러 설정 → 템플릿」 목록에 「XenoAtlas 한국어판 (스팀덱)」이 나오게 합니다.
set -e
DIR="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
SRC="$DIR/xenoatlas_korean_neptune.vdf"
done_any=0
for STEAM in "$HOME/.steam/steam" "$HOME/.local/share/Steam"; do
  [ -d "$STEAM" ] || continue
  T="$(readlink -f "$STEAM")/controller_base/templates"
  mkdir -p "$T"
  cp -f "$SRC" "$T/xenoatlas_korean_neptune.vdf"
  echo "넣음: $T/xenoatlas_korean_neptune.vdf"
  done_any=1
done
if [ "$done_any" = 0 ]; then
  echo "스팀 폴더(~/.steam/steam)를 찾지 못했습니다. 스팀을 한 번 실행한 뒤 다시 하세요."
  exit 1
fi
echo
echo "끝났습니다. 스팀을 다시 시작한 뒤(게임 모드로 돌아가기),"
echo "게임 → 컨트롤러 설정 → 현재 배치 → 템플릿 에서 「XenoAtlas 한국어판 (스팀덱)」을 고르세요."
