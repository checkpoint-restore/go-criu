GO ?= go
CRIU ?= criu
CRIT_SRC := $(shell find . -type f -name '*.go')
CRIT_CLI := cmd/main.go

bin/crit: $(CRIT_SRC)
	$(GO) build ${GOFLAGS} -o $@ $(CRIT_CLI)

../test/loop/loop: ../test/loop/loop.c
	$(MAKE) -C ../test/loop

# The image names contain the PID. Without the rm, the images of an earlier
# dump would stay in the directory next to the new images.
test-imgs: ../test/loop/loop
	$(eval PID := $(shell ../test/loop/loop))
	rm -rf $@
	mkdir -p $@
	$(CRIU) dump -v4 -o dump.log -D $@ -t $(PID)
	$(CRIU) restore -v4 -o restore.log -D $@ -d
	kill -9 $(PID)

unit-test: test-imgs
	$(eval GOFLAGS ?= -cover)
	$(GO) test ${GOFLAGS} -v . ./cli

clean:
	@rm -f bin/crit
	@rm -rf test-imgs

.PHONY: unit-test clean
