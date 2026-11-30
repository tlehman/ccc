# ccc: the Catechism of the Catholic Church on the command line.
#
#   make                  native binary (./ccc)
#   make ccc.wasm         WebAssembly (WASI preview 1) for the browser shell
#   make fetch            re-crawl vatican.va into catechism.txt.gz, the
#                         text embedded in both binaries
#   make install          copy ./ccc to /usr/local/bin

all: ccc

ccc: *.go catechism.txt.gz
	go build -o $@ .

ccc.wasm: *.go catechism.txt.gz
	GOOS=wasip1 GOARCH=wasm go build -trimpath -ldflags='-s -w' -o $@ .

fetch: ccc
	./ccc fetch | gzip -9n > catechism.txt.gz.tmp && mv catechism.txt.gz.tmp catechism.txt.gz

install: ccc
	sudo install ./ccc /usr/local/bin/ccc

clean:
	rm -f ccc ccc.wasm

.PHONY: all fetch install clean
