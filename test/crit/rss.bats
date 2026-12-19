#!/usr/bin/env bats

CRIT=""
LOOP_IMG_DIR=""
TMP_IMG_DIR=""
IMG_DIR=""
PAGEMAP_IMG=""
MM_IMG=""
PAGEMAP_JSON=""
MM_JSON=""

setup() {
	# BATS_TEST_DIRNAME is set by bats to the directory containing this file.
	CRIT="${BATS_TEST_DIRNAME}/../../crit/bin/crit"
	LOOP_IMG_DIR="${BATS_TEST_DIRNAME}/test-imgs/loop"

	if [[ ! -x "$CRIT" ]]; then
		skip "crit binary not found; run 'make -C crit bin/crit'"
	fi
	if [[ ! -d "$LOOP_IMG_DIR" ]]; then
		skip "checkpoint images not found; run 'make -C test/crit test-imgs'"
	fi

	TMP_IMG_DIR="$(mktemp -d)"
	IMG_DIR="$TMP_IMG_DIR/loop"
	PAGEMAP_JSON="$TMP_IMG_DIR/pagemap.json"
	MM_JSON="$TMP_IMG_DIR/mm.json"
	cp -a "$LOOP_IMG_DIR" "$IMG_DIR"

	for pagemap in "$IMG_DIR"/pagemap-*.img; do
		[[ -f "$pagemap" ]] || continue
		pid="${pagemap##*/pagemap-}"
		pid="${pid%.img}"
		[[ "$pid" =~ ^[0-9]+$ ]] || continue
		if [[ -f "$IMG_DIR/mm-$pid.img" ]]; then
			PAGEMAP_IMG="$pagemap"
			MM_IMG="$IMG_DIR/mm-$pid.img"
			break
		fi
	done
}

teardown() {
	if [[ -n "$TMP_IMG_DIR" && -d "$TMP_IMG_DIR" ]]; then
		rm -rf "$TMP_IMG_DIR"
	fi
}

@test "crit x rss accepts a pagemap entry before the first VMA" {
	run "$CRIT" decode -i "$MM_IMG" -o "$MM_JSON"
	[ "$status" -eq 0 ]

	run "$CRIT" decode -i "$PAGEMAP_IMG" -o "$PAGEMAP_JSON"
	[ "$status" -eq 0 ]

	python3 - "$MM_JSON" "$PAGEMAP_JSON" <<'PY'
import json
import os
import sys

mm_path, pagemap_path = sys.argv[1:]

with open(mm_path) as mm_file:
    mm = json.load(mm_file)
with open(pagemap_path) as pagemap_file:
    pagemap = json.load(pagemap_file)

first_vma_start = int(mm["entries"][0]["vmas"][0]["start"])
page_size = os.sysconf("SC_PAGE_SIZE")
new_vaddr = first_vma_start - 2 * page_size
if new_vaddr < 0:
    new_vaddr = first_vma_start - page_size
if new_vaddr < 0:
    raise SystemExit("first VMA starts too low for a preceding page")

entry = {
    "vaddr": str(new_vaddr),
    "compat_nr_pages": 1,
    "flags": 4,
    "nr_pages": "1",
}
pagemap["entries"].insert(1, entry)

with open(pagemap_path, "w") as pagemap_file:
    json.dump(pagemap, pagemap_file)
PY

	run "$CRIT" encode -i "$PAGEMAP_JSON" -o "$PAGEMAP_IMG"
	[ "$status" -eq 0 ]

	run "$CRIT" x "$IMG_DIR" rss
	[ "$status" -eq 0 ]
	[[ "$output" != *"panic:"* ]]
}
