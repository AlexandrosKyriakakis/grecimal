RUSTC ?= rustc
CLANG ?= clang
RUSTFLAGS = -O --crate-type=lib -C panic=abort -C no-redzone=yes
PLATFORM := $(shell go env GOOS)_$(shell go env GOARCH)
OBJECTS = decimal_$(PLATFORM).syso $(if $(filter linux_amd64,$(PLATFORM)),vector_linux_amd64.syso)
TARGET_darwin_arm64 = aarch64-apple-darwin
TARGET_darwin_amd64 = x86_64-apple-darwin
TARGET_linux_arm64 = aarch64-unknown-linux-gnu
TARGET_linux_amd64 = x86_64-unknown-linux-gnu
FEATURES = $(shell $(RUSTC) --target $(TARGET_linux_amd64) -C target-cpu=$(1) --print cfg | sed -n 's/^target_feature="\(.*\)"/-\1/p')
DISABLE = $(filter-out $(call FEATURES,x86-64-v4),$(call FEATURES,znver5))

.PHONY: build all fuzz bench

build: $(OBJECTS)
	go build ./...

all: decimal_darwin_arm64.syso decimal_darwin_amd64.syso decimal_linux_arm64.syso decimal_linux_amd64.syso vector_linux_amd64.syso

decimal_darwin_%.syso: rust/*.rs Makefile
	$(RUSTC) $(RUSTFLAGS) --emit=obj --target $(TARGET_darwin_$*) rust/decimal.rs -o $@

decimal_linux_arm64.syso: TARGET = $(TARGET_linux_arm64)
decimal_linux_arm64.syso: MODEL = -C code-model=tiny
decimal_linux_amd64.syso vector_linux_amd64.syso: TARGET = $(TARGET_linux_amd64)
vector_linux_amd64.syso: MODEL = -C target-cpu=znver5 -C target-feature=$(shell echo $(DISABLE) | tr ' ' ',')
vector_linux_amd64.syso: RENAME = s/gre_/gr4_/g

decimal_linux_arm64.syso decimal_linux_amd64.syso vector_linux_amd64.syso: rust/*.rs Makefile
	$(RUSTC) $(RUSTFLAGS) $(MODEL) --emit=asm --target $(TARGET) rust/decimal.rs -o $@.asm
	sed -E 's/^[[:space:]]*\.section[[:space:]]+\.(text|rodata).*/.text/; s/\.prefalign([[:space:]]+[0-9]+).*/.p2align\1/; $(RENAME)' $@.asm | \
		$(CLANG) --target=$(TARGET) -c -x assembler -o $@ -
	$(RM) $@.asm

fuzz: $(OBJECTS)
	set -e; for target in FuzzDecimal FuzzDivMod FuzzColumn FuzzExact FuzzParse; do \
		go -C fuzz test -run='^$$' -fuzz="^$$target$$" -fuzztime=30s -fuzzminimizetime=100x; \
	done

bench: $(OBJECTS)
	go -C benchmarks test -run='^$$' -bench=. -benchmem -benchtime=200ms -count=5
