# mem.sh binary: memory after half an hour of a real PC's load, idle, then after using the page
B=$1; D=$(mktemp -d /tmp/mem.XXXX); cd "$(dirname "$0")/.."
$B -dir $D -hours .5 -busy 90 > $D.out 2>&1 & P=$!
sleep ${2:-45}; rss() { awk '/RssAnon/{printf "%.1f MB private", $2/1024}' /proc/$P/status; echo ", threads $(ls /proc/$P/task | wc -l)"; }
echo "$B quiet: $(rss)"; kill -USR1 $P; sleep 1; cp /tmp/bb.heap $D.heap1
K=$(cat $D/session.key); C="curl -s -o /dev/null --noproxy 127.0.0.1 -b lookylook47811=$K"; U=http://127.0.0.1:47811; N=$(date +%s%3N); A=$((N-1700000))
for i in 1 2 3; do for u in boot "range?from=$A&to=$N&n=1000" "span?from=$A&to=$N" "who?res=c&from=$A&to=$N&n=240" "at?t=$((N-1500000))" insights devices "brief?from=$A&to=$N" "net?watch=1"; do $C "$U/api/$u"; done; done
echo "$B just after use: $(rss)"; sleep 40; echo "$B 40 s later: $(rss)"; kill -USR1 $P; sleep 1; cat $D.out | grep live; cp /tmp/bb.heap $D.heap2; echo "$D.heap2"
kill -INT $P
