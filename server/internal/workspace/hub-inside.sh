#!/bin/sh
# Yeni ad alanlarında root olarak başlar; Windows'a, öteki projelere ve aygıtlara giden yolları kapatıp yetkisini bırakır.
set -e
mode=$1 id=$2 limit=$3 command=$4
mount --make-rprivate /
mount -t proc -o nosuid,nodev,noexec proc /proc
dns=$(cat /etc/resolv.conf)
mkdir -p /project /home/hub
mount --bind "/work/$id" /project
mount --bind "/work/$id.home" /home/hub
for d in /work /mnt /run /sys /usr/lib/wsl /media; do
	[ -d $d ] && mount -t tmpfs -o size=1m,mode=755 none $d
done
mount -t tmpfs -o size=512m,mode=1777 none /tmp
mount --bind /dev/null /init
mkdir /run/dev
for d in null zero full random urandom; do
	touch /run/dev/$d
	mount --bind /dev/$d /run/dev/$d
done
ln -s /proc/self/fd /run/dev/fd
ln -s /proc/self/fd/0 /run/dev/stdin
ln -s /proc/self/fd/1 /run/dev/stdout
ln -s /proc/self/fd/2 /run/dev/stderr
mkdir /run/dev/shm
mount -t tmpfs -o size=256m,mode=1777 none /run/dev/shm
mount --rbind /run/dev /dev
if [ "$mode" = open ]; then
	mkdir /mnt/wsl && echo "$dns" > /mnt/wsl/resolv.conf # /etc/resolv.conf buraya bağlıdır
else
	ip link set lo up
fi
cd /project
exec env -i HOME=/home/hub USER=hub PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin LANG=C.UTF-8 CI=1 TERM=dumb NO_COLOR=1 \
	setpriv --reuid=1000 --regid=1000 --clear-groups --bounding-set=-all --inh-caps=-all --no-new-privs --seccomp-filter /usr/local/lib/hub.bpf \
	timeout -k 5 "$limit" sh -c "$command"
