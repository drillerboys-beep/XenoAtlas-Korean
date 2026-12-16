module xenoatlas-ko-patch

go 1.24.7

require (
	github.com/klauspost/compress v1.18.0
	golang.org/x/image v0.29.0
)

require golang.org/x/text v0.27.0 // indirect

// golang.org/x 모듈은 같은 소스의 GitHub 미러(github.com/golang/...)에서 받습니다.
replace golang.org/x/image => github.com/golang/image v0.29.0

replace golang.org/x/text => github.com/golang/text v0.22.0
