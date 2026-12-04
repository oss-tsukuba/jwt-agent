#!/usr/bin/env python3
#
# dummy JWT server for tests/test.sh
#
# usage: dummy-jwt-server.py STATE_DIR
#
# STATE_DIR/port: port number to listen
# STATE_DIR/log:  path and body of each request
#
# the response depends on the path of the URL

import base64
import json
import os
import sys
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

state = sys.argv[1]


def b64(d):
    return base64.urlsafe_b64encode(json.dumps(d).encode()).rstrip(b'=').decode()


def jwt(payload):
    return b64({'alg': 'none'}) + '.' + b64(payload) + '.sig'


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get('Content-Length', 0)))
        with open(os.path.join(state, 'log'), 'a') as f:
            f.write('%s %s\n' % (self.path, body.decode()))
        mode = self.path.split('/')[1]
        now = int(time.time())
        code = 200
        if mode == 'good':
            text = jwt({'exp': now + 3600})
        elif mode == 'short':
            text = jwt({'exp': now + 13})
        elif mode == 'expired':
            text = jwt({'exp': now - 10})
        elif mode == 'huge':
            text = jwt({'exp': 1e18})
        elif mode == 'noexp':
            text = jwt({'sub': 'x'})
        elif mode == 'nodot':
            text = '<html>not a JWT</html>'
        elif mode == 'empty':
            text = ''
        elif mode == 'big':
            text = 'a' * (2 * 1024 * 1024)
        elif mode == 'redirect':
            self.send_response(307)
            self.send_header('Location', '/redirected/jwt')
            self.send_header('Content-Length', '0')
            self.end_headers()
            return
        else:
            code = 500
            text = 'error'
        data = text.encode()
        self.send_response(code)
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


server = HTTPServer(('127.0.0.1', 0), Handler)
with open(os.path.join(state, 'port.tmp'), 'w') as f:
    f.write('%d\n' % server.server_address[1])
os.rename(os.path.join(state, 'port.tmp'), os.path.join(state, 'port'))
server.serve_forever()
