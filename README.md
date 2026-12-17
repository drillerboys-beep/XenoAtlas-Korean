# 제노기어스 아틀라스(XenoAtlas) 한국어 패치

팬 PC 포트 **XenoAtlas**를 한국어로 즐기기 위한 비공식·비영리 패치입니다.

- **게임 전체(대사·동영상 자막)**: 기그그그 님과 제작진이 완성한 제노기어스 한글패치(완전 한글화)
- **XenoAtlas 메뉴·실행 화면**: 이 패치의 한국어 번역
- **글꼴**: 대사·메뉴·동영상 자막의 한글·영문·숫자를 [SUITE](https://sun.fo/suite) 로 그리고 원작 글꼴 색을 재현 (1.1.0부터)

> 이 저장소에는 제노기어스 게임 파일, 한글패치 파일, XenoAtlas 파일이 **하나도 들어 있지 않습니다.**
> 글자 그림은 SUITE 글꼴(SIL OFL 1.1)로 미리 그려 넣었습니다(`licenses/SUITE-OFL.txt`).
> 설치 프로그램이 내 PC에 있는 XenoAtlas 파일을 읽어 한국어판 파일을 그 자리에서 만듭니다.
> 파이썬 같은 다른 프로그램은 설치하지 않아도 됩니다.

---

## 감사의 말

이 패치는 여러 분들이 오랜 시간 정성을 다해 쌓아 올린 작업 위에 한국어 한 겹을 얹었을 뿐입니다.
그 노고에 깊은 존경과 진심 어린 감사를 드립니다.

- **제노기어스를 만든 스퀘어(현 스퀘어 에닉스) 제작진께**
  28년이 지나도 잊히지 않는 이야기와 세계를 남겨 주셔서 감사합니다.
- **XenoAtlas 팀께**
  원작 디스크의 동작을 한 장면씩 확인해 가며 새 엔진 위에 되살려 주신 노고에 깊이 감사드립니다.
  누구나 자기 언어로 즐길 수 있도록 언어 패치 기능을 열어 두신 덕분에 이 한국어 패치도 만들 수 있었습니다.
- **제노기어스 한글패치 제작진께** (기그그그 님, 사과이즈 님, yoolose 님, 열일곱살 님, 그미래 님, 일광면 님, 혜성 님)
  수십 년 동안 제노기어스를 우리말로 즐길 날만 기다려 온 팬으로서, 완전 한글화를 이뤄 주신 데 그저 감사할 따름입니다.
  방대한 대사와 깊은 세계관을 우리말로 옮기고 오랜 시간 다듬어 주신 덕분에, 마침내 제노기어스를 우리말로 온전히 만날 수 있게 되었습니다.
  그 모든 노고에 진심으로 감사드립니다.
- **번역 도구를 나눠 온 SadNES cITy와 개발자분들께**
  여러분이 만들고 나눠 주신 번역 도구가 한글패치의 바탕이 되었습니다. 감사합니다.
- **SUITE 글꼴을 만들어 무료로 공개해 주신 SUNN 님께**
  한글과 영문·숫자가 한 화면에서 고르게 어울리도록 다듬은 SUITE 덕분에, 제노기어스의 대사와 메뉴·자막을 한결 또렷하고 읽기 편한 글자로 만날 수 있게 되었습니다.
  좋은 글꼴을 누구나 쓸 수 있게 나눠 주셔서 진심으로 감사드립니다.
  (1.0.x 판에 쓴 세방고딕을 무료로 배포해 주신 세방그룹께도 감사드립니다.)

> **To the XenoAtlas team** — Thank you, sincerely, for rebuilding Xenogears with such care, scene by scene,
> and for opening the language-patch feature to fan translations. This Korean patch exists only because of your work.
> It ships none of your files, keeps the Korean build from sending crash reports to your server so our bugs never reach you,
> and will be taken down at once if you ask.

---

## 바뀐 점

**1.1.0**
- 글꼴을 SUITE로 바꿨습니다. 대사창·메뉴·동영상 자막의 한글뿐 아니라 영문·숫자·부호까지 SUITE로 통일했습니다(대사창 줄바꿈·폭은 원작 그대로).
- 메뉴 문장이 한글 낱말 가운데에서 줄이 바뀌던 문제를 고쳤습니다(낱말 단위로 줄바꿈).
- 세이브·불러오기 안내의 조사 오류를 고쳤습니다(예: 「마지막 저장를」 → 「마지막 저장: 그 장소의 입구에서 불러옴」). 빈칸(%s)에 들어갈 말에 따라 조사가 틀릴 수 있는 문장 40여 곳을 조사가 필요 없게 다듬었습니다.
- 메뉴에서 글자가 없어 빈칸으로 나오던 `~` `>` 를 다른 표기로 바꿨습니다.
- 자동 저장 표시의 「자동 저장 중...」 점이 보이지 않던 문제를 고쳤습니다.
- 세방고딕을 따로 받는 단계가 없어졌습니다.
- 게임 안 버튼 표시: PS 기호(○ □ △ ×)와 대사 속 ☆ ※ 화살표를 도트를 키운 모양 대신 원작 자리·크기의 매끈한 선으로 다시 그렸습니다.
- 버튼 표시에 **Steam Deck**(A/B/X/Y, L1·R1·L2·R2, L3·R3, ⧉·☰)을 더했습니다. 스팀덱에서는 자동으로 이 표시가 나오고, 옵션의 조작 설정 → 배치에서 바꿀 수 있습니다.
- 스팀덱 조작 템플릿(`스팀덱_조작템플릿`)을 넣었습니다. 뒷버튼에 빠른 저장·불러오기, 캐논/HD 전환, Atlas 옵션을, 오른쪽 트랙패드에 마우스를 배정합니다.

**1.0.1** 대사 HD 글꼴, 퀘스트 목표 번역, 메뉴 문구 다듬기, 패드 아이콘

---

# 설치 가이드 (윈도우)

순서대로 따라 하기만 하면 됩니다. 처음 한 번만 하면 됩니다.

## 준비물 — 받을 것 3개

| 무엇 | 받는 곳 | 받으면 생기는 파일 |
|---|---|---|
| ① 한글패치 1.4 | [기그그그 님 블로그 게시물](https://blog.naver.com/hyunjun0803jun/224086745609) (꼭 이 게시물에서) | `Xenogears.zip` |
| ② XenoAtlas V1.0 | [MEGA 다운로드](https://mega.nz/file/erQRTbRT#t2gWpOcG-VmntXG4Np5jEToQPaUZy3zn0S0IgOZ8CXY) · 링크가 안 되면 [XenoAtlas Discord](https://discord.com/invite/9vGrmzvsMt) 공지 | `XenoAtlas_V1.0.zip` |
| ③ 이 한국어 패치 | 이 페이지 오른쪽 **Releases** | `XenoAtlas-Korean_v1.1.0.zip` |

그리고 **내가 가진 제노기어스 북미판 디스크 2장**이 필요합니다.
(글꼴은 패치에 들어 있어 따로 받을 것이 없습니다.)

---

## STEP 1. 북미판 디스크를 파일로 만들기

> 이미 `bin`·`cue` 파일이 있으면 건너뛰세요.

1. ImgBurn 같은 프로그램으로 디스크 2장을 **bin/cue** 파일로 만듭니다.
2. 결과: `bin` 2개 + `cue` 2개

## STEP 2. 한글패치 적용하기

1. `Xenogears.zip` 압축을 풉니다.
2. 안에 있는 `xdeltaUI` 폴더의 **`xdeltaUI.exe`** 를 실행합니다.
3. 아래처럼 칸 3개를 채우고 **Patch** 를 누릅니다. 몇 분 걸립니다(「응답 없음」이 떠도 기다리세요).

   | 칸 | CD1 할 때 | CD2 할 때 |
   |---|---|---|
   | Patch | `USA-KOR-CD1.xdelta` | `USA-KOR-CD2.xdelta` |
   | Source File | 북미판 CD1 `bin` | 북미판 CD2 `bin` |
   | Output File | `Xenogears KOR (Disc 1).bin` | `Xenogears KOR (Disc 2).bin` |

4. 새 폴더를 만들고 이름을 **`KOR`** 로 바꿉니다.
5. `KOR` 폴더에 아래 4개를 넣습니다.
   ```
   Xenogears KOR (Disc 1).bin   ← 방금 만든 파일
   Xenogears KOR (Disc 2).bin   ← 방금 만든 파일
   Xenogears KOR (Disc 1).cue   ← Xenogears.zip 안에 있음
   Xenogears KOR (Disc 2).cue   ← Xenogears.zip 안에 있음
   ```
6. 북미판 **원본** `bin`·`cue` 는 지우지 마세요. 다음 단계에서 씁니다.

## STEP 3. XenoAtlas 풀기

1. `XenoAtlas_V1.0.zip` 압축을 풉니다. 위치는 아무 데나 괜찮습니다(예: `D:\Games\XenoAtlas`).
   **`Program Files` 와 바탕화면은 피하세요.**
2. 북미판 **원본** `bin` 2개 + `cue` 2개를 XenoAtlas 폴더 안 **`Discs`** 폴더에 넣습니다.
3. STEP 2에서 만든 **`KOR` 폴더를 통째로** XenoAtlas 폴더 안에 넣습니다.

## STEP 4. 한국어 패치 설치

1. `XenoAtlas-Korean_v1.1.0.zip` 을 **우클릭 → 속성** → 아래쪽 **「차단 해제」 체크** → 확인
   (「차단 해제」가 안 보이면 그냥 넘어가세요.)
2. 압축을 풀고, 나온 **`XenoAtlas-Korean` 폴더를 XenoAtlas 폴더 안에** 넣습니다.
3. `XenoAtlas-Korean` 폴더의 **`한국어 패치 설치.exe`** 를 더블클릭합니다.
   - 파란 창 「Windows의 PC 보호」가 뜨면: **추가 정보 → 실행**
4. **「설치가 끝났습니다」** 가 나오면 성공입니다. 아래 디스크 확인 결과가 이렇게 나오면 완벽합니다.
   ```
   Discs    ... → 북미판 원본 CD1
   Discs    ... → 북미판 원본 CD2
   KOR      ... → 한글패치 1.4 적용 CD1
   KOR      ... → 한글패치 1.4 적용 CD2
   ```
5. 엔터를 누르면 창이 닫힙니다.

설치가 끝난 XenoAtlas 폴더는 이렇게 생겼습니다.
```
XenoAtlas\
├─ Discs\  ← 북미판 원본 bin 2개 + cue 2개
├─ KOR\  ← 한글패치 bin 2개 + cue 2개
├─ XenoAtlas-Korean\  ← 이 패치 (안에 「한국어 패치 설치.exe」)
├─ XenoAtlas.exe
└─ 제노기어스 아틀라스 한국어판.bat  ← 설치하면 생김. 앞으로 이걸로 실행
```

## STEP 5. 첫 실행 — 게임 안에서 한글패치 넣기 (처음 한 번)

1. XenoAtlas 폴더의 **`제노기어스 아틀라스 한국어판.bat`** 을 더블클릭합니다.
2. 디스크를 읽는 동안 기다립니다(1~3분).
3. 「게임 텍스트 언어」 화면에서 **언어 패치 가져오기...** → **파일이나 폴더 고르기...** → XenoAtlas 폴더 안 **`KOR`** 폴더를 고릅니다.
4. 이름 칸에 **`한국어`** 를 적습니다.
5. 목록에서 **한국어** 를 고르고 **이 언어 쓰기** 를 누릅니다.
6. 「언어, 동영상, 음성」 화면에서 **동영상 음성: 일본어** 를 권장합니다(한글패치가 일본판 기준 번역).
7. 게임을 **한 번 껐다가** `제노기어스 아틀라스 한국어판.bat` 으로 다시 켭니다.
   가져오기 때 게임이 만든 대사 글꼴(도트 글자를 그대로 키운 것)을 깔끔한 HD 글꼴(SUITE)로 바꿉니다. 처음 한 번만 몇 초 걸립니다.

**끝! 다음부터는 `제노기어스 아틀라스 한국어판.bat` 만 실행하면 됩니다.**

---

## 막힐 때

| 이런 게 보이면 | 이렇게 하세요 |
|---|---|
| 파란 창 「Windows의 PC 보호」 | **추가 정보 → 실행**. STEP 4-1의 「차단 해제」를 하면 안 뜹니다. |
| 백신이 `한국어 패치 설치.exe` 를 막음 | 서명 없는 개인 제작 프로그램이라 생기는 오진입니다. 이 저장소의 소스(`src`)로 GitHub가 직접 빌드한 파일입니다. 예외로 허용하거나 Releases에서 다시 받으세요. |
| 「XenoAtlas 폴더를 찾지 못했습니다」 | `XenoAtlas-Korean` 폴더가 **`XenoAtlas.exe` 가 있는 폴더 안**에 있는지 확인하세요. 압축 파일 안에서 바로 실행해도 이렇게 나옵니다. |
| 「XenoAtlas 버전이 다릅니다」 | XenoAtlas **V1.0 (build a63c60770)** 이 필요합니다. 새 버전 대응을 기다려 주세요. |
| 디스크 확인이 「알 수 없는 디스크」 | 북미판 원본이 아니거나 STEP 2가 잘못된 것입니다. 해당 디스크를 다시 만드세요. |
| 게임 안 메뉴가 한국어가 아님 | **ATLAS 옵션 → 언어와 모드 → 메뉴 언어 → 한국어** |
| 가져오기에서 「이 폴더에서 패치를 적용한 USA 디스크를 찾지 못했습니다」 | **파일이나 폴더 고르기...** 로 `KOR` 폴더를 골랐는지, `KOR` 폴더에 한글패치 `bin` 2개와 `cue` 2개가 다 있고 이름이 STEP 2와 똑같은지 확인하세요. |

## 제거

`한국어 패치 설치.exe` 를 다시 실행 → **2** 를 누르면 패치가 만든 파일만 지웁니다. 원래 `XenoAtlas.exe` 는 그대로입니다.

## XenoAtlas가 업데이트되면

`한국어 패치 설치.exe` 를 다시 실행하세요. 버전이 다르면 패치가 멈추고 알려 줍니다(새 버전 대응을 기다려 주세요).

---

## 스팀덱

**Proton (권장, XenoAtlas 제작진이 시험한 방식)**
1. 윈도우 PC에서 STEP 4까지 마친 XenoAtlas 폴더를 통째로 스팀덱으로 옮깁니다.
2. 데스크톱 모드 Steam → **비 Steam 게임 추가** → `XenoAtlas_ko.exe`
3. 속성 → 호환성: **Proton Experimental** / 시작 옵션에 아래를 붙여 넣기
   ```
   ATLAS_CRASH_SEND=0 %command%
   ```
4. STEP 5를 스팀덱에서 한 번 더 합니다(Proton은 저장 위치가 따로라서).
5. 가져오기를 마친 뒤 게임을 끄고, 데스크톱 모드 Konsole에서 아래를 한 번 실행합니다(대사 글꼴을 HD 한글로 바꿈).
   ```
   XenoAtlas-Korean/xenoatlas-ko-patch-linux --font-only
   ```

**스팀덱 조작 템플릿 (선택)**
- 데스크톱 모드 Konsole에서 `bash XenoAtlas-Korean/스팀덱_조작템플릿/설치.sh` → 스팀 다시 시작
- 게임 → 컨트롤러 설정 → 현재 배치 → 템플릿 → 「XenoAtlas 한국어판 (스팀덱)」
- L4 빠른 저장 A1 · R4 빠른 불러오기 A1(두 번 눌러 결정) · L5 캐논/HD 화면 · R5 Atlas 옵션 · 오른쪽 트랙패드 마우스 (빠른 저장은 옵션에서 켜야 함)

**리눅스 전용판 (XenoAtlas 첫 버전, 시험 단계)**
1. XenoAtlas의 `Linux/HOW_TO.txt` 순서대로 리눅스판을 풀고 `lay_pc_files.sh` 까지 실행합니다.
2. 이 패치 폴더를 리눅스판 XenoAtlas 폴더 안에 넣고 Konsole에서:
   ```
   chmod +x XenoAtlas-Korean/xenoatlas-ko-patch-linux && XenoAtlas-Korean/xenoatlas-ko-patch-linux
   ```
3. 실행: `XenoAtlas_Korean.sh` (비 Steam 게임으로 추가, Proton 끔). 대사 글꼴은 이 실행기가 알아서 바꿉니다.

---

## 문제 신고

| 문제 | 신고할 곳 |
|---|---|
| 게임 대사 번역 오류 | [한글패치 블로그 게시물](https://blog.naver.com/hyunjun0803jun/224086745609) 댓글 |
| 메뉴 한국어·동영상 자막·설치 문제 | 이 저장소의 **Issues** |
| XenoAtlas 자체 버그 | 한국어 패치 **없이도** 같은 문제가 생길 때만 [XenoAtlas Discord](https://discord.com/invite/9vGrmzvsMt) |

## 알아둘 점

- 한국어판은 메뉴 언어 목록의 「일본어」 자리를 「한국어」로 씁니다. 일본어 메뉴는 원래 `XenoAtlas.exe` 로 실행하면 됩니다.
- 동영상 자막은 한글패치 **1.4** 기준이고, 엔딩 노래 부분은 넣지 않았습니다.
- 오프닝의 「너희도 신처럼 되리라」는 한글패치 원본 자막처럼 빨간색으로 표시하되, 괄호 없이 띄웁니다.
- 한국어판은 충돌 보고서를 XenoAtlas 팀 서버로 보내지 않습니다. 보고서는 `Ctrl+F2` 폴더에 남습니다.
- 대사 글꼴: 한글·영문·숫자·부호(「」『』, 말줄임표 등)는 SUITE Bold로 다시 그리고, 버튼 기호(○ × △ □)·가나·한자는 XenoAtlas 팀이 그린 일본어판 HD 글꼴을 씁니다. 글자 칸 크기는 원작 그대로라 줄바꿈·대사창 폭은 바뀌지 않습니다. 게임이 만든 원래 글꼴은 같은 폴더에 `dialogue_font_hd.page.원본` 으로 보관합니다.
- SUITE에 모양이 비어 있는 네 글자(겍·렢·쩬·뭠)는 같은 초·중성 글자와 같은 받침 글자의 조각을 이어 그렸습니다.
- 메뉴 영문·숫자는 원래 영문 글꼴 파일을 건드리지 않고 사본(`dialogue_font_x8_ko_ui.png`)에 그려, 한국어판만 그 사본을 봅니다.
- 퀘스트 목표 문장은 XenoAtlas가 새로 넣은 글이라 이 패치에서 번역했습니다. 이름·지명은 한글패치 표기를 따릅니다.
- 엑스박스 패드의 보기·메뉴 버튼 아이콘(원래 「VW」「MN」 글자)을 실제 버튼 모양(겹친 네모, 가로줄 셋)으로 바꿔 그립니다.

---

## 이 저장소의 구성

| 경로 | 내용 |
|---|---|
| `src/` | 설치 프로그램 소스(Go). 데이터를 실행 파일 안에 넣어 빌드합니다 |
| `src/data/ui_ko.json` | 메뉴 한국어 번역. **원작 문구는 담지 않고** 위치(스크립트·상수 번호)·확인용 해시·한국어만 담았습니다 |
| `src/data/subtitles_ko.json` | 동영상 한국어 자막(한글패치 자막을 그대로 옮김)과 표시 시각 |
| `src/data/dialogue_ko.json` | 대사 HD 글꼴에서 다시 그릴 칸 번호와 글자 표 |
| `src/data/*_la.png` | SUITE로 미리 그린 글자 그림(2채널: 속색 비율·불투명도). 설치할 때 원작 글꼴 색으로 칠해 붙입니다 |
| `licenses/SUITE-OFL.txt` | SUITE 글꼴 라이선스(SIL OFL 1.1) |
| `steaminput/` | 스팀덱 조작 템플릿(스팀 인풋 배치 파일)과 설치 스크립트 — 이 저장소에서 직접 작성 |
| `설치 가이드.html` | 이 가이드를 Releases 압축 파일에 함께 넣은 것 |
| `.github/workflows/release.yml` | 태그를 올리면 GitHub가 소스에서 직접 설치 프로그램을 빌드해 Releases에 올립니다 |

## 출처·크레딧

- **원작**: 제노기어스(Xenogears) © 1998 SQUARE (현 SQUARE ENIX). 이 패치는 스퀘어 에닉스와 관계없는 비공식 팬 작업입니다.
- **XenoAtlas**: XenoAtlas 팀 — [Discord](https://discord.com/invite/9vGrmzvsMt)
- **제노기어스 한글패치**: [블로그](https://blog.naver.com/hyunjun0803jun/224086745609) · [작업 저장소 XGKOR](https://github.com/poketony/XGKOR)
  - 패치 제작 총괄: 기그그그
  - 초벌 번역: 기그그그, 사과이즈, yoolose, 열일곱살
  - 번역 검수: 기그그그
  - 번역 시트 제작: 열일곱살
  - 테스트 플레이: 기그그그, 사과이즈
  - 툴 제작: 그미래, 일광면
  - Special Thanks: 혜성
- **글꼴**: SUITE 2.040 © 2023 SUNN — [sun.fo/suite](https://sun.fo/suite), SIL Open Font License 1.1 (Reserved Font Name 「SUITE」). 이 패치에는 글꼴 파일이 아니라 SUITE로 그린 글자 그림이 들어 있습니다.
  (1.0.x 의 세방고딕 2.0 © 세방그룹 은 1.1.0부터 쓰지 않습니다.)
- **XenoAtlas 메뉴·퀘스트 목표 한국어 번역, 동영상 자막 이식, 대사 HD 글꼴, 설치 프로그램**: 이 저장소

## 권리 안내

- 비영리 팬 패치입니다. 유료 판매·후원 연결에 쓰지 마세요.
- 한글패치 제작진의 요청대로 **패치된 디스크 이미지(ROM)는 배포하지 마세요.**
- 권리자께서 요청하시면 즉시 내리겠습니다. 이 저장소의 Issues로 알려 주세요.
- 설치 프로그램 코드(`src/*.go`)는 MIT 라이선스입니다. `src/data/` 의 번역·자막은 각 원저작자의 권리를 따르며 MIT 대상이 아닙니다(`LICENSE` 참고). SUITE로 그린 글자 그림(`src/data/*_la.png`)은 SIL OFL 1.1 을 따릅니다.
