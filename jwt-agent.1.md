% jwt-agent(1)
%
% December 4, 2026

# NAME

jwt-agent - Obtain and keep refreshing a JSON Web Token

# SYNOPSIS

| **jwt-agent** [-s _URL_] ... [-l _user_] [-f] [-t _timeout_] [\--allow-http]
| **jwt-agent** \--status
| **jwt-agent** \--stop [-t _timeout_]
| **jwt-agent** \--version

# DESCRIPTION

**jwt-agent** obtains a JSON Web Token (JWT) from a [JWT
server](https://github.com/oss-tsukuba/jwt-server.git), and keeps
refreshing it before it expires.  It runs in the background unless
the -f option is specified.

jwt-agent asks for a passphrase at startup to obtain a JWT from a JWT
server.  When the standard input is not a terminal, the passphrase is
read from the standard input.  jwt-agent keeps running until it is
stopped by the \--stop option, or an error occurs.  When jwt-agent is
already running, it is replaced by the new one.

By default, jwt-agent stores the JWT at /tmp/jwt_user_u$UID/token.jwt,
which can be changed by the JWT_USER_PATH environment variable.  The
directory to store the JWT should be owned by the user, and should not
be writable by others.  It should not be a symbolic link.

The URL of a JWT server should start with https://.  HTTP redirects
are not followed.

When multiple -s options are specified, jwt-agent tries the JWT
servers in order until it obtains a JWT.  At startup, jwt-agent exits
if no JWT server is available.  Once it is running, it keeps retrying
until a JWT server becomes available.  If the passphrase is incorrect,
jwt-agent exits.

The JWT is refreshed when 80% of the time to the expiration has
passed.  The interval to refresh the JWT is at least 10 seconds, and
at most one day.

Errors after startup are reported to syslog.

# OPTIONS

-s _URL_
: specifies the URL of a JWT server.  It should start with https://
unless the \--allow-http option is specified.  When this option is not
specified, the JWT_SERVER_URL environment variable is used.

-l _user_
: specifies a user name.  When this option is not specified, the
LOGNAME environment variable is used.

-f
: runs in the foreground instead of the background.

-t _timeout_
: specifies the timeout in seconds to wait for the first JWT at
startup, or to wait for jwt-agent to stop.  The default is 60 seconds.

\--allow-http
: allows the URL of a JWT server that starts with http://.  This is
insecure since the passphrase is sent in clear text.

\--status
: checks whether jwt-agent is running or not.

\--stop
: stops jwt-agent.  The JWT is not removed, and it is valid until it
expires.

\--version
: displays the version number.

# EXIT STATUS

0
: jwt-agent started or stopped successfully.  For the \--status
option, jwt-agent is running.

1
: An error occurred.  For the \--status and \--stop options, jwt-agent
is not running.

2
: A usage error occurred, or the timeout expired.

# ENVIRONMENT

JWT_USER_PATH
: path to the JSON Web Token.  The default is
/tmp/jwt_user_u$UID/token.jwt.

JWT_SERVER_URL
: URL of a JWT server.  Multiple URLs can be specified separated by
spaces.

LOGNAME
: user name.

# FILES

The following files are in the same directory as the JSON Web Token.

token.jwt
: JSON Web Token.

jwt-agent.pid
: process ID of jwt-agent.

jwt-agent.out, jwt-agent.err
: standard output and standard error of jwt-agent, when neither of
them is a terminal.
