#!/bin/sh
# Copyright 2026 nfltr
# SPDX-License-Identifier: Apache-2.0
#
# run.sh WORK N SIZE: make N files of SIZE bytes under WORK (once), send
# them to WORK/dst-<n> by bench/many, each end's wall time and peak RSS
# (macOS /usr/bin/time -l; GNU time -v on Linux) printed. WORK must be
# empty but for an earlier run's tree. BIN: a built bench/many.
set -eu
work=$1 n=$2 size=$3
bin=${BIN:-$work/many}
[ -n "${BIN:-}" ] || go build -o "$bin" "$(dirname "$0")"
if [ ! -d "$work/src-$n-$size/many" ]; then
	mkdir -p "$work/src-$n-$size"
	"$bin" -mode make -n "$n" -size "$size" -dir "$work/src-$n-$size"
fi
dst=$work/dst-$n-$size-$$
mkdir -p "$dst"
sock=$work/s-$$.sock
rm -f "$sock"
if [ "$(uname)" = Darwin ]; then t="/usr/bin/time -l"; else t="/usr/bin/time -v"; fi
$t "$bin" -mode send -dir "$work/src-$n-$size/many" -sock "$sock" >"$work/send-$$.log" 2>&1 &
pid=$!
until [ -S "$sock" ] || ! kill -0 $pid 2>/dev/null; do sleep 1; done
$t "$bin" -mode recv -dir "$dst" -sock "$sock" >"$work/recv-$$.log" 2>&1 || true
wait $pid || true
for e in send recv; do
	echo "== $e"
	grep -E "send:|recv:|maximum resident|Maximum resident|real|Elapsed" "$work/$e-$$.log"
done
rm -rf "${dst:?}" "$sock"
