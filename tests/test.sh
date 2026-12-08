#!/bin/sh
#
# tests for jwt-agent using a dummy JWT server
#
# usage: tests/test.sh
#
# jwt-agent-core should be built in advance.  python3 is required

top=$(cd "$(dirname "$0")/.." && pwd)
agent=$top/jwt-agent
core=$top/jwt-agent-core

[ -x "$core" ] || { echo >&2 "$core: not found, run make"; exit 2; }

work=$(mktemp -d) || exit 2
srv_pid=
sleep_pid=
reaper_pid=
cleanup() {
  trap - 0 1 2 15
  for f in "$work"/d*/jwt-agent.pid; do
    [ -f "$f" ] && kill "$(cat "$f")" 2>/dev/null
  done
  kill $srv_pid $sleep_pid $reaper_pid 2>/dev/null
  rm -rf "$work"
  exit $status
}
status=2
trap cleanup 0 1 2 15

mkdir "$work/srv"
python3 "$top/tests/dummy-jwt-server.py" "$work/srv" &
srv_pid=$!
i=0
while [ ! -f "$work/srv/port" ]; do
  i=$((i + 1))
  [ $i -le 50 ] || { echo >&2 "cannot start the dummy JWT server"; exit; }
  sleep 0.1
done
U=http://127.0.0.1:$(cat "$work/srv/port")
log=$work/srv/log
out=$work/out

nfail=0
n=0

# check DESCRIPTION COMMAND...
check() {
  desc=$1
  shift
  if "$@"; then
    echo "ok: $desc"
  else
    echo "NG: $desc"
    nfail=$((nfail + 1))
  fi
}

not() { ! "$@"; }
quiet() { "$@" >/dev/null 2>&1; }

# use a new directory to store the JWT
newdir() {
  n=$((n + 1))
  D=$work/d$n
  mkdir "$D"
  JWT_USER_PATH=$D/token.jwt
  export JWT_USER_PATH
}

# start MODE [OPTION...]
start() {
  mode=$1
  shift
  echo "${PASS-pass}" |
    "$agent" --allow-http -t 5 -l user -s "$U/$mode" "$@" >"$out" 2>&1
}

# run jwt-agent-core for 2 seconds, and count the number of requests
count_requests() {
  : >"$log"
  echo pass | "$core" -allow-http -l user -s "$U/$1" >/dev/null 2>&1 &
  sleep 2
  kill "$(cat "$D/jwt-agent.pid")" 2>/dev/null
  wc -l <"$log"
}

running() { "$agent" --status >/dev/null 2>&1; }
# a terminated process remains as a zombie until its parent waits for
# it, and kill -0 succeeds for it.  it remains forever in a container
# without an init process
is_zombie() {
  read -r stat <"/proc/$1/stat" 2>/dev/null || return 1
  case ${stat##*) } in Z*) return 0;; *) return 1;; esac
}
alive() { kill -0 "$1" 2>/dev/null && ! is_zombie "$1"; }
pid() { cat "$D/jwt-agent.pid"; }

# start, status and stop
newdir
PASS='pa ss\w'
check "start" start good
unset PASS
check "passphrase is passed as it is" \
  grep -q -F 'pass=pa+ss%5Cw&user=user' "$log"
check "message of jwt-agent-core is displayed" grep -q 'Output JWT to' "$out"
check "JWT is stored" test -s "$D/token.jwt"
check "status of a running agent" running
old=$(pid)
check "restart" start good
check "agent is replaced" test "$old" != "$(pid)"
check "old agent is killed" not alive "$old"
check "copy of the old JWT is removed" not test -e "$D/token.jwt.bak"
check "stop" quiet "$agent" --stop
check "status of a stopped agent" not running
check "PID file is removed" not test -e "$D/jwt-agent.pid"

# URL
newdir
start good
old=$(pid)
echo pass | "$agent" -t 5 -l user -s "$U/good" >"$out" 2>&1
check "http:// is refused without --allow-http" grep -q 'https://' "$out"
check "running agent is not killed by a refused URL" test "$old" = "$(pid)"
check "running agent is alive" running
PASS=
check "empty passphrase is refused" not start good
unset PASS
check "running agent is not killed by an empty passphrase" running
"$agent" --stop >/dev/null

# directory to store the JWT
newdir
chmod 777 "$D"
check "directory writable by others is refused" not start good
check "no JWT in the directory writable by others" not test -e "$D/token.jwt"
newdir
ln -s "$D" "$work/link"
JWT_USER_PATH=$work/link/token.jwt
check "symbolic link to a directory is refused" not start good
newdir
echo precious >"$work/victim"
ln -s "$work/victim" "$D/token.tmp"
ln -s "$work/victim" "$D/token.jwt.tmp"
check "start with symbolic links in the directory" start good
check "symbolic link is not followed" grep -q precious "$work/victim"
"$agent" --stop >/dev/null
newdir
JWT_USER_PATH=$D/new/token.jwt
"$agent" >/dev/null 2>&1
check "usage error does not create the directory" not test -e "$D/new"

# invalid responses
for mode in nodot noexp empty big error redirect; do
  newdir
  check "$mode: start fails" not start $mode
  check "$mode: JWT is not stored" not test -e "$D/token.jwt"
  check "$mode: PID file is removed" not test -e "$D/jwt-agent.pid"
  check "$mode: status" not running
done
check "redirect is not followed" not grep -q redirected "$log"
newdir
echo pass | "$agent" --allow-http -t 5 -l user -s http://127.0.0.1:1/ \
  >"$out" 2>&1
check "start fails when the JWT server is down" not running
check "reason of the failure is displayed" grep -q 'error:' "$out"
check "output files are removed" \
  not test -e "$D/jwt-agent.out.new" -o -e "$D/jwt-agent.err.new"

# PID file
newdir
sleep 300 &
sleep_pid=$!
echo $sleep_pid >"$D/jwt-agent.pid"
check "unrelated process is not a running agent" not running
check "start with a stale PID file" start good
check "unrelated process is not killed by start" quiet kill -0 $sleep_pid
"$agent" --stop >/dev/null
echo $sleep_pid >"$D/jwt-agent.pid"
check "stop with a stale PID file fails" not quiet "$agent" --stop
check "unrelated process is not killed by stop" quiet kill -0 $sleep_pid
check "stale PID file is removed by stop" not test -e "$D/jwt-agent.pid"
kill $sleep_pid
sleep_pid=
for content in -1 0 '1 2' x; do
  echo "$content" >"$D/jwt-agent.pid"
  check "invalid PID file ($content)" not running
done

# interval to refresh the JWT
newdir
check "expired JWT does not cause many requests" \
  test "$(count_requests expired)" -le 1
newdir
check "too large exp does not cause many requests" \
  test "$(count_requests huge)" -le 1
newdir
: >"$log"
start short
sleep 12
check "JWT is refreshed" test "$(wc -l <"$log")" -ge 2
"$agent" --stop >/dev/null

# options
newdir
"$agent" -s >"$out" 2>&1
check "missing argument of an option" grep -q 'requires an argument' "$out"
"$agent" -t abc -l user -s "$U/good" >"$out" 2>&1 </dev/null
check "invalid timeout" grep -q 'invalid timeout' "$out"
newdir
: >"$log"
echo pass | JWT_SERVER_URL="$U/error" "$agent" --allow-http -t 5 -l user \
  -s "$U/good" >"$out" 2>&1
check "-s takes precedence over JWT_SERVER_URL" not grep -q '^/error' "$log"
check "start with -s and JWT_SERVER_URL" running
"$agent" --stop >/dev/null
: >"$log"
echo pass | JWT_SERVER_URL="$U/error $U/good" "$agent" --allow-http -t 5 \
  -l user >"$out" 2>&1
check "multiple URLs in JWT_SERVER_URL" grep -q '^/error' "$log"
check "start with JWT_SERVER_URL" running
"$agent" --stop >/dev/null
mkdir "$work/bin"
ln -s "$agent" "$work/bin/jwt-agent"
echo pass | PATH=$top:$PATH "$work/bin/jwt-agent" --allow-http -t 5 -l user \
  -s "$U/good" >"$out" 2>&1
check "start via a symbolic link" running
"$agent" --stop >/dev/null

# a terminated agent that remains as a zombie, as in a container
# without an init process

# start the agent under a parent that never waits for it
start_orphan() {
  rm -f "$work/ready"
  python3 "$top/tests/subreaper.py" "$work/ready" sh -c \
    "echo pass | '$agent' --allow-http -t 5 -l user -s '$U/good'" \
    >"$out" 2>&1 &
  reaper_pid=$!
  i=0
  while [ ! -f "$work/ready" ]; do
    i=$((i + 1))
    [ $i -le 100 ] || return 1
    kill -0 $reaper_pid 2>/dev/null || return 1
    sleep 0.1
  done
}
if [ -r /proc/self/stat ]; then
  newdir
  if start_orphan; then
    old=$(pid)
    check "start under a parent that does not wait" running
    check "stop an agent that becomes a zombie" quiet "$agent" --stop -t 5
    check "stopped agent remains as a zombie" is_zombie "$old"
    check "status of a zombie agent" not running
    check "PID file is removed after a zombie agent is stopped" \
      not test -e "$D/jwt-agent.pid"
    kill $reaper_pid 2>/dev/null

    newdir
    start_orphan
    old=$(pid)
    kill -KILL "$old"
    sleep 0.2
    check "killed agent remains as a zombie" is_zombie "$old"
    check "status with the PID file of a zombie agent" not running
    check "stop with the PID file of a zombie agent fails" \
      not quiet "$agent" --stop -t 5
    check "PID file of a zombie agent is removed by stop" \
      not test -e "$D/jwt-agent.pid"
    old=
    check "start after a zombie agent" start good
    check "agent is running after a zombie agent" running
    "$agent" --stop >/dev/null
    kill $reaper_pid 2>/dev/null
  else
    kill $reaper_pid 2>/dev/null
    echo "skip: tests with a zombie agent (not supported on this system)"
  fi
fi

if [ $nfail -eq 0 ]; then
  echo "all tests passed"
  status=0
else
  echo "$nfail test(s) failed"
  status=1
fi
