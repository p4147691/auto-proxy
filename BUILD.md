# 후보 소스 빌드

Go 1.27.5 (공식 SHA-256 검증본), Node.js가 필요합니다. Windows 실행 파일은 AMD64 대상입니다. 프로젝트 루트에서 macOS/Linux 빌드 예:

```sh
mkdir -p dist
cd helper
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -o ../dist/AutoProxyHost.exe .
host_sha=$(sha256sum ../dist/AutoProxyHost.exe | cut -d' ' -f1)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-H=windowsgui -X main.hostHash=$host_sha" -o ../dist/Install-Helper.exe ./setup
cp origin.txt ../dist/origin.txt
cd ..
node --test tests/*.test.mjs
```

WireProxy는 ZIP에 재배포하지 않습니다. 설치 시 [공식 v1.1.3 릴리스](https://github.com/windtf/wireproxy/releases/tag/v1.1.3)에서 Windows AMD64 에셋을 받고, 소스에 고정된 SHA-256과 일치할 때만 추출합니다. 도우미가 쓰는 확장 ID는 이 Chrome 개발자 로드 후보 전용입니다. 웹 스토어에 올릴 때 그 확장 ID가 확정되면 등록 ID와 패키지를 다시 빌드해야 합니다.
