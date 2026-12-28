# The real Windows ping loop against a stand-in connection that comes and goes.
WP=${WINEHOME:-/tmp/wp}/.wine; cd "$(dirname "$0")/.."; export DISPLAY=:99; pkill -f '[b]btest.exe -elev'; sleep 2
(GOOS=windows CGO_ENABLED=0 go build -tags standin -trimpath -ldflags "-H windowsgui -s -w" -o /tmp/bbtest.exe ./cmd/lookylook)
P=$WP/drive_c/standin/ping.txt; echo u > $P; D=$(mktemp -d $WP/drive_c/png.XXXX); W="C:\\$(basename $D)"
(tools/win.sh /tmp/bbtest.exe -elevated -noui -dir "$W" >/tmp/new.out 2>&1 &); sleep 25
K=$(cat $D/session.key); C="curl -s -m 9 --noproxy 127.0.0.1 -b lookylook47811=$K"; U=http://127.0.0.1:47811
say(){ echo "== $1"; $C $U/api/report | grep -i "  ping "; }
say "all fine"; grep "Ping " $WP/drive_c/standin/log.txt
echo o > $P; sleep 40; say "only 1.1.1.1 silent for 40 s"
echo u > $P; sleep 5; echo i > $P; sleep 45; say "both internet addresses drop 3 in 5"
echo u > $P; sleep 75; say "fine again"
echo l > $P; sleep 20; echo u > $P; sleep 70; say "router dropped for 20 s, over"
grep "Ping \|BAD" $WP/drive_c/standin/log.txt | tail -5
for f in $D/inc/* $D/incidents.json; do echo $f; done | head; echo $D > /tmp/png.dir
$C "$U/api/incidents" | head -c 200; echo
