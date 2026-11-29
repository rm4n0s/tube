# The HTTP server of the VM test of macOS (scripts/mac-root.sh --vm): it runs in the Linux VM
# and answers every GET with "from <the client's address>".
import http.server
import sys


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        body = ("from " + self.client_address[0]).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


http.server.HTTPServer(("0.0.0.0", int(sys.argv[1])), Handler).serve_forever()
