#!/bin/sh
#закрываю серверам домашнюю сеть
#systemd зовет сразу после докера
#не вышло = докер не стартует

#МОГУ ДОПУСТИТЬ ОШИБКИ, ПО ЭТОМУ 
#ЕСЛИ КТОТО ЗНАЕТСЯ ТО ПРОШУ ПРОВЕРИТЬ
#КАК СДЕЛАТЬ ЛУЧШЕ

set -eu

docker="$XDG_RUNTIME_DIR/dockerd-rootless"

#место где живут конты
inside(){
    nsenter -U --preserve-credentials -n -m -t "$(cat "$docker/child_pid")" nsenter --net="$docker/netns" "$@"
}

#через что те выходят
out=$(inside ip -o route show default | awk '{print $5}')
if [ -z "$out" ]; then
    echo "не нашел выход наружу" >&2
    exit 1
fi

#запрет
inside iptables -N EASYGROUND
for home in 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 100.64.0.0/10 169.254.0.0/16; do
    inside iptables -A EASYGROUND -d "$home" -j REJECT
done
inside iptables -I DOCKER-USER -o "$out" -m conntrack --ctstate NEW -j EASYGROUND
