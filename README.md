# jwt-agent

**jwt-agent** obtains a JSON Web Token (JWT) from a [JWT
server](https://github.com/oss-tsukuba/jwt-server.git), and keeps
refreshing it before it expires.  It runs in the background unless
the -f option is specified.

## Usage
```
Usage: jwt-agent [-s URL] ... [-l user] [-f] [-t timeout] [--allow-http]
       jwt-agent --status
       jwt-agent --stop [-t timeout]
       jwt-agent --version
```

jwt-agent asks for a passphrase at startup to obtain a JWT from a JWT
server.  When the standard input is not a terminal, the passphrase is
read from the standard input.  jwt-agent keeps running until it is
stopped by `jwt-agent --stop`, or an error occurs.  When jwt-agent is
already running, it is replaced by the new one.

The -s option specifies the URL of a JWT server.  When it is not
specified, the `JWT_SERVER_URL` environment variable is used.  The URL
should start with https://.  The --allow-http option allows http://,
but it is insecure since the passphrase is sent in clear text.

The -l option specifies the user name.  When it is not specified, the
`LOGNAME` environment variable is used.

By default, jwt-agent stores the JWT at
`/tmp/jwt_user_u$UID/token.jwt`, which can be changed by the
`JWT_USER_PATH` environment variable.  The directory to store the JWT
should be owned by the user, and should not be writable by others.
It should not be a symbolic link.

When multiple -s options are specified, jwt-agent tries the JWT
servers in order until it obtains a JWT.  At startup, jwt-agent exits
if no JWT server is available.  Once it is running, it keeps retrying
until a JWT server becomes available.  If the passphrase is incorrect,
jwt-agent exits.

The -t option specifies the timeout in seconds to wait for the first
JWT at startup, or to wait for jwt-agent to stop.  The default is 60
seconds.

`jwt-agent --status` checks whether jwt-agent is running or not.  The
exit status is 0 if it is running.

`jwt-agent --stop` stops jwt-agent.  The JWT is not removed, and it is
valid until it expires.

`jwt-agent --version` displays the version number.

See the manual page jwt-agent(1) for details.

## How to build and install

jwt-agent-core is written in Go.  Go 1.18 or later is required.

    % make
    % sudo make PREFIX=/usr/local install

The default `PREFIX` is /usr.

The manual page jwt-agent.1 is generated from jwt-agent.1.md by
pandoc.  pandoc is required only when jwt-agent.1.md is modified.

## How to test

    % make check

It tests jwt-agent using a dummy JWT server.  python3 is required.
