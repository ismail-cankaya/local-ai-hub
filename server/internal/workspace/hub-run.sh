#!/bin/sh
# hub-run <kip> <alan> <saniye> <komut>: komutu kapalı alanda çalıştırır (ADR-0034).
# kip: closed (ağ yok), open (ağ var), stdin (ağ yok, girdi komuta gider)
mode=$1 id=$2 limit=$3 command=$4
case $id in *[!A-Z0-9]*|"") exit 96;; esac
mkdir -p "/work/$id" "/work/$id.home" && chown 1000:1000 "/work/$id" "/work/$id.home" && touch "/work/$id" "/work/$id.home" || exit 97
# Bir aydır kullanılmayan kopyalar temizlenir.
find /work -mindepth 1 -maxdepth 1 -mtime +30 -exec rm -rf {} + 2>/dev/null

cg=/sys/fs/cgroup/hub-$id
echo "+memory +pids" > /sys/fs/cgroup/cgroup.subtree_control
mkdir -p "$cg" && echo 2G > "$cg/memory.max" && echo 0 > "$cg/memory.swap.max" && echo 256 > "$cg/pids.max" || exit 97
echo 1 > "$cg/memory.oom.group"

net=--net
[ "$mode" = open ] && net=
exec 3<&0
if [ "$mode" = stdin ]; then input=/dev/fd/3; else input=/dev/null; fi
sh -c 'echo $$ > "$0/cgroup.procs" && exec "$@"' "$cg" \
	unshare --mount --pid --fork --kill-child --ipc --uts $net /usr/local/bin/hub-inside "$mode" "$id" "$limit" "$command" < $input 3<&- &
pid=$!
if [ "$mode" != stdin ]; then
	# Servis kapanırsa ya da iş kesilirse girdi biter, içeride ne varsa ölür.
	(cat <&3 >/dev/null; echo 1 > "$cg/cgroup.kill") 2>/dev/null &
fi
wait $pid
code=$?
echo 1 > "$cg/cgroup.kill" 2>/dev/null
exit $code
