.PHONY: vet test build swift app dmg install clean

vet:
	go vet ./...

test:
	go test -race -count=1 ./...

build:
	mkdir -p bin
	go build -o bin/gdg ./cmd/gdg

swift:
	cd macos/GDGMenuBar && swift build -c release

app:
	bash ./scripts/build-app.sh

dmg:
	bash ./scripts/build-dmg.sh

install:
	bash ./scripts/install-menubar.sh

clean:
	rm -rf bin dist macos/GDGMenuBar/.build
