BIN := bin
LDFLAGS := -s -w
CMD := ./cmd/codewiki

.PHONY: build build-all install clean fmt vet

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN)/codewiki.exe $(CMD)

build-all:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN)/codewiki.exe $(CMD)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN)/codewiki-linux-amd64 $(CMD)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN)/codewiki-darwin-arm64 $(CMD)

install: build-all
	mkdir -p skill/bin
	cp $(BIN)/* skill/bin/

fmt:
	go fmt ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN)
