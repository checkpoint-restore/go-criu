#!/usr/bin/env bats

CRIT=""
PKTSK_DIR=""

setup() {
	CRIT="${BATS_TEST_DIRNAME}/../../crit/bin/crit"
	PKTSK_DIR="${BATS_TEST_DIRNAME}/test-imgs/pktsk"

	if [[ ! -x "$CRIT" ]]; then
		skip "crit binary not found; run 'make -C crit bin/crit'"
	fi
	if [[ ! -f "$PKTSK_DIR/pstree.img" ]]; then
		skip "checkpoint images not found; run 'make -C test/crit test-imgs'"
	fi
}

@test "crit x sk shows the type and protocol of a packet socket" {
	run "$CRIT" x "$PKTSK_DIR" sk
	[ "$status" -eq 0 ]
	[[ "$output" == *'"fd_type": "PACKETSK"'* ]]
	[[ "$output" == *'"type": "RAW"'* ]]
	[[ "$output" == *'"protocol": "ALL"'* ]]
}

@test "crit x sk shows the protocol of a netlink socket without a type" {
	run "$CRIT" x "$PKTSK_DIR" sk
	[ "$status" -eq 0 ]
	[[ "$output" == *'"fd_type": "NETLINKSK"'* ]]
	[[ "$output" == *'"protocol": "XFRM"'* ]]
	[ "$(grep -c '"type":' <<<"$output")" -eq 1 ]
}

@test "crit x sk shows the state of a netlink socket" {
	run "$CRIT" x "$PKTSK_DIR" sk
	[ "$status" -eq 0 ]
	[[ "$output" == *'"protocol": "XFRM"'*'"state": "UNCONNECTED"'* ]]
	[[ "$output" == *'"protocol": "ROUTE"'*'"state": "CONNECTED"'* ]]
	[[ "$output" != *'"state": "ESTABLISHED"'* ]]
}
