package main

import (
  "bufio"
  "flag"
  "fmt"
  "io"
  "log"
  "log/syslog"
  "net/http"
  "net/url"
  "os"
  "strconv"
  "strings"
  "syscall"
  "time"
  "encoding/json"
  "os/user"
  "path/filepath"

  b64 "encoding/base64"

)

var (
  server     = flag.String("s", "", "JWT Server URL")
  lock       = flag.String("lock", "jwt-agent.pid", "Process ID")
  userId     = flag.String("l", "", "User Name")
  allowHttp  = flag.Bool("allow-http", false, "allow http:// URL (insecure)")
  uid        string
  dir        string
  lockFile   string
  servers     []string
  basename   = "token.jwt"
)

const (
  // maximum size of a JWT in bytes
  maxTokenSize = 1024 * 1024
  // minimum and maximum interval to refresh a JWT in seconds
  minInterval = 10
  maxInterval = 24 * 60 * 60
  // interval to check the clock while sleeping
  checkInterval = 60 * time.Second
)

// hide the password in the URL not to display it
func redact(s string) string {
  u, err := url.Parse(s)
  if err != nil {
    return "(invalid URL)"
  }
  return u.Redacted()
}

func fatal(msg string) {
  fmt.Fprintln(os.Stderr, msg)
  log.Fatalln(msg)
}

// the directory should be owned by the user, and should not be
// writable by others.  otherwise, others can steal the JWT, or can
// make this program overwrite files or kill processes
func checkDir(dir string) error {
  fi, err := os.Lstat(dir)
  if err != nil {
    return err
  }
  if !fi.IsDir() {
    return fmt.Errorf("%s: not a directory", dir)
  }
  st, ok := fi.Sys().(*syscall.Stat_t)
  if !ok || int(st.Uid) != os.Geteuid() {
    return fmt.Errorf("%s: not owned by you", dir)
  }
  if fi.Mode().Perm() & 022 != 0 {
    return fmt.Errorf("%s: writable by group or others", dir)
  }
  return nil
}

// check whether the process is jwt-agent-core or not, since the
// process ID may be reused by an unrelated process
func isAgent(pid int) bool {
  self, err := os.ReadFile("/proc/self/comm")
  if err != nil {
    // no procfs, cannot check
    return true
  }
  comm, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
  if err != nil {
    return false
  }
  return string(comm) == string(self)
}

func setupLog() {
  logger, err := syslog.New(syslog.LOG_INFO, "jwt-agent")
  if err == nil {
    log.SetOutput(logger)
  } else {
    fmt.Fprintln(os.Stderr, "syslog disabled, error messages will be abandoned")
    log.SetOutput(io.Discard)
  }
}

// remove the PID file if it is mine
func removePidFile() {
  pid, err := os.ReadFile(lockFile)
  if err == nil && strings.TrimSpace(string(pid)) == strconv.Itoa(os.Getpid()) {
    os.Remove(lockFile)
  }
}

// sleep for the specified seconds.  time.Sleep() does not count the
// time while the system is suspended.  check the clock periodically
// not to leave the JWT expired after the system is resumed
func sleepSeconds(sec int64) {
  d := time.Duration(sec) * time.Second
  // Round(0) strips the monotonic clock reading to use the wall clock
  deadline := time.Now().Round(0).Add(d)
  for {
    remaining := time.Until(deadline)
    if remaining <= 0 {
      return
    }
    if remaining > d {
      // the clock is set back
      deadline = time.Now().Round(0).Add(d)
      remaining = d
    }
    if remaining > checkInterval {
      remaining = checkInterval
    }
    time.Sleep(remaining)
  }
}

func setup() {
  cuser, err := user.Current()
  if err != nil {
    fatal(err.Error())
  }

  uid = cuser.Uid

  path := os.Getenv("JWT_USER_PATH")

  if (path != "") {
    basename = filepath.Base(path)
    dir = filepath.Dir(path)
  } else {
    dir = "/tmp/jwt_user_u" + uid
  }

  if _, err := os.Lstat(dir); os.IsNotExist(err) {
    os.Mkdir(dir, 0700)
  }

  lockFile = dir + "/" + *lock

  err = checkDir(dir)
  if err != nil {
    fatal(err.Error())
  }

  pid := os.Getpid()

  oldPid, err := os.ReadFile(lockFile)
  if err == nil {
    targetPid, err := strconv.Atoi(strings.TrimSpace(string(oldPid)))
    if err == nil && targetPid > 0 && targetPid != pid && isAgent(targetPid) {
      process, err := os.FindProcess(targetPid)
      if err == nil {
        err = process.Kill()
        if err != nil {
           log.Println(err)
        }
      }
    }
  }

  file, err := os.OpenFile(lockFile, os.O_WRONLY | os.O_CREATE | os.O_TRUNC |
    syscall.O_NOFOLLOW, 0600)
  if err != nil {
    fatal(err.Error())
  }
  defer file.Close()

  _, err = file.WriteString(strconv.Itoa(pid))
  if err != nil {
    fatal(err.Error())
  }
}

func new_servers(ss []string, pos int) []string {
  sliceSize := len(ss)

  if pos == 0 || sliceSize <= pos {
    return ss
  }
  org1 := ss[0:pos]
  org2 := ss[pos:sliceSize]
  return append(org2, org1...)
}

// obtain a JWT, store it, and return the interval in seconds to refresh it
func getToken(userId string, passphrase string, initial bool) (int64, error) {
  var new_ss []string
  var lastErr error
  var body []byte

  values := url.Values{}
  values.Set("user", userId)
  values.Add("pass", passphrase)

  client := &http.Client{
    Timeout: 10 * time.Second,
    // do not follow redirects not to send the passphrase to another server
    CheckRedirect: func(req *http.Request, via []*http.Request) error {
      return http.ErrUseLastResponse
    },
  }

  sec := 1

  for {
    all_err := true

    for i:= 0; i < len(servers); i++ {
      serverPath := strings.TrimRight(servers[i], "/")
      endpoint := fmt.Sprintf("%s/jwt", serverPath)
      req, err := http.NewRequest(
        "POST",
        endpoint,
        strings.NewReader(values.Encode()),
      )
      if err != nil {
        return 0, err
      }

      req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

      resp, err := client.Do(req)

      if err != nil {
        lastErr = err
        log.Println(err)
        continue
      }

      if resp.StatusCode != 200 {
        resp.Body.Close()
        lastErr = fmt.Errorf("%s: %s", redact(endpoint), resp.Status)
        log.Println(lastErr)
        continue
      }

      body, err = io.ReadAll(io.LimitReader(resp.Body, maxTokenSize + 1))
      resp.Body.Close()
      if err != nil {
        lastErr = err
        log.Println(err)
        continue
      }

      new_ss = new_servers(servers, i)
      all_err = false
      break
    }

    if all_err {
      if initial {
        var names []string
        for _, s := range servers {
          names = append(names, redact(s))
        }
        return 0, fmt.Errorf("%s, error: %w", strings.Join(names, " "), lastErr)
      } else {
        log.Printf("retry after %d seconds\n", sec)

        time.Sleep(time.Duration(sec) * time.Second)

        if sec >= 64 {
          sec = 64
        } else {
          sec *= 2
        }
        continue
      }
    }
    servers = new_ss
    break
  }

  if len(body) > maxTokenSize {
    return 0, fmt.Errorf("jwt-agent, too large JWT")
  }

  token := string(body)

  if token == "" {
    return 0, fmt.Errorf("jwt-agent, Authentication error (exited)")
  }

  // do not store an invalid token
  limit, err := parseToken(token)
  if err != nil {
    return 0, fmt.Errorf("Invalid Token: %w", err)
  }

  // create a new file not to follow a symbolic link, and not to
  // reuse a file prepared by others
  file, err := os.CreateTemp(dir, "token.tmp.*")
  if err != nil {
      return 0, err
  }
  tmpname := file.Name()
  _, err = file.WriteString(token)
  if err == nil {
    err = file.Close()
  } else {
    file.Close()
  }
  if err == nil {
    err = os.Rename(tmpname, dir + "/" + basename)
  }
  if err != nil {
      os.Remove(tmpname)
      return 0, err
  }

  if initial {
    fmt.Printf("Output JWT to %s\n", dir + "/" + basename)
  }

  return limit, nil
}

// return the interval in seconds to refresh the JWT
func parseToken(tokenString string) (int64, error) {
  parts := strings.Split(tokenString, ".")
  if len(parts) != 3 {
    return 0, fmt.Errorf("not a JWT")
  }

  payload, err := b64.RawURLEncoding.DecodeString(
    strings.TrimRight(parts[1], "="))
  if err != nil {
    return 0, err
  }

  var claims struct {
    Exp *float64 `json:"exp"`
  }

  if err = json.Unmarshal(payload, &claims); err != nil {
    return 0, err
  }
  if claims.Exp == nil {
    return 0, fmt.Errorf("no exp claim")
  }

  now := time.Now().Unix()

  limit := (*claims.Exp - float64(now)) * 0.8

  // limit the range not to overflow.  otherwise, the servers are
  // flooded with requests
  if limit > maxInterval {
    limit = maxInterval
  } else if !(limit >= 0) {
    limit = 0
  }

  return int64(limit), nil
}

func main() {
  flag.Parse()

  if (*server == "" || *userId == "") {
    fmt.Fprintln(os.Stderr,
      "Usage: jwt-agent-core [-allow-http] -s {URL} -l {USER}")
    os.Exit(2)
  }

  servers = strings.Fields(*server)

  // do not send the passphrase in clear text
  for _, s := range servers {
    u, err := url.Parse(s)
    if err != nil || u.Host == "" ||
       (u.Scheme != "https" && !(u.Scheme == "http" && *allowHttp)) {
      fmt.Fprintln(os.Stderr, redact(s) + ": URL should start with https://" +
        " (--allow-http allows http://, but it is insecure)")
      os.Exit(1)
    }
  }

  setupLog()

  err := protectMemory()
  if err != nil {
    log.Println(err)
  }

  // the passphrase may include spaces
  line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
  passphrase := strings.TrimSpace(line)

  // check it before killing the running jwt-agent-core in setup()
  if passphrase == "" {
    fatal(*userId + ": empty passphrase")
  }

  setup()

  initial := true

  for {
    limit, err := getToken(*userId, passphrase, initial)
    if err != nil {
      removePidFile()
      fatal(*userId + ": " + err.Error())
    }

    // do not flood the servers with requests when the JWT expires
    // very soon or already expired
    if limit < minInterval {
      log.Printf("too short lifetime of JWT, retry after %d seconds\n",
        minInterval)
      limit = minInterval
    }

    initial = false
    sleepSeconds(limit)
  }
}
