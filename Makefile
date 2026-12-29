.PHONY: build test vet demo clean

build:
	go build -o deadwood ./cmd/deadwood

test:
	go test ./...

vet:
	go vet ./...

demo: build
	./deadwood demo --html report.html --cut-sheet actions.csv

clean:
	rm -f deadwood deadwood.exe report.html actions.csv
