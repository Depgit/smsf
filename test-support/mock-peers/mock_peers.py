import json
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit


OPERATOR = {"tenantId": "enterprise1", "serviceID": "slice1"}
CONFIG_PORT = int(os.environ.get("SMSF_MOCK_CONFIG_PORT", "8080"))
NRF_PORT = int(os.environ.get("SMSF_MOCK_NRF_PORT", "8081"))
MOCK_ADDRESS = f"smsf-mock-peers:{CONFIG_PORT}"
MOCK_NRF_ADDRESS = f"smsf-mock-peers:{NRF_PORT}"
CONTEXTS = {}
CONTEXTS_LOCK = threading.Lock()


def json_bytes(value):
    return json.dumps(value, separators=(",", ":")).encode()


class MockHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, _format, *_args):
        pass

    def _respond(self, status, body=b"", content_type="application/json"):
        if not isinstance(body, bytes):
            body = json_bytes(body)
        self.send_response(status)
        if body:
            self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if body:
            self.wfile.write(body)

    def _request_body(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length) if length else b""
        try:
            return raw, json.loads(raw) if raw else None
        except (UnicodeDecodeError, json.JSONDecodeError):
            return raw, raw.decode("utf-8", errors="replace")

    def _handle(self):
        raw, request_body = self._request_body()
        path = urlsplit(self.path)
        port = self.server.server_port
        print(
            json.dumps(
                {
                    "direction": "request",
                    "port": port,
                    "method": self.command,
                    "path": self.path,
                    "headers": dict(self.headers.items()),
                    "body": request_body,
                },
                ensure_ascii=False,
            ),
            flush=True,
        )

        status, response_body, content_type = self._route(
            port, path.path, path.query, request_body, raw
        )
        self._respond(status, response_body, content_type)
        print(
            json.dumps(
                {
                    "direction": "response",
                    "port": port,
                    "method": self.command,
                    "path": self.path,
                    "status": status,
                    "body": response_body,
                },
                ensure_ascii=False,
                default=str,
            ),
            flush=True,
        )

    def _route(self, port, path, query, body, raw):
        if port == CONFIG_PORT and path.endswith("/services") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "servicesInfo": {
                    "UDSF": {"serviceNames": {"UDSF": MOCK_ADDRESS}},
                    "NFCM": {
                        "serviceNames": {
                            "NFCONFIGURATION": MOCK_ADDRESS,
                            "CONFIGURATION": MOCK_ADDRESS,
                            "STATISTICS": MOCK_ADDRESS,
                        }
                    },
                    "TIMER": {"serviceNames": {"TIMER": MOCK_ADDRESS}},
                    "UDM": {"serviceNames": {"UDM": MOCK_ADDRESS}},
                    "SMSF": {
                        "serviceNames": {
                            "SMSF": "service-enterprise1-slice1-smsf.ns-enterprise1.svc.cluster.local:8080",
                            "NRFPROXY": MOCK_ADDRESS,
                        }
                    },
                },
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/timer") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "timers": {"SMSF": {"StatsCollectionInterval": 20}},
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/httpConfig") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "serviceHttpConf": {
                    "SMSF": {
                        "httpDialRetryCount": 1,
                        "httpDialTimeOut": 5,
                        "httpDialWaitTime": 1,
                        "httpIdleTimeOut": 30,
                        "httpReadTimeOut": 30,
                        "httpWriteTimeOut": 30,
                    }
                },
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/logging") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "logging": {
                    "SMSF": {
                        "logEnv": "VM",
                        "logFile": "/tmp/smsf-mock.log",
                        "logLevel": 2,
                    }
                },
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/nwConfig") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "plmnIds": [{"mcc": "001", "mnc": "01"}],
                "supportedDnns": ["internet"],
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/roamOutProfileConfig") and self.command == "GET":
            return 200, {
                "operatorIdentifier": OPERATOR,
                "roamOutPlmnIDList": [],
            }, "application/json"

        if port == CONFIG_PORT and path.endswith("/tlsConfig") and self.command == "GET":
            return 200, {}, "application/json"

        if port == CONFIG_PORT and path.endswith("/config-data/subs-to-notify") and self.command == "POST":
            subscription = body if isinstance(body, dict) else {}
            subscription["subscriptionId"] = "mock-smsf-config-subscription"
            return 201, subscription, "application/json"

        if port == CONFIG_PORT and path.endswith("/stats/smsfContext") and self.command == "POST":
            return 204, b"", "application/json"

        if port == NRF_PORT and path.endswith("/nf-instance/nrfproxyconfig") and self.command == "GET":
            return 200, {"nfInstanceId": "123e4567-e89b-12d3-a456-426614174000"}, "application/json"

        if port == NRF_PORT and path.endswith("/discover/nf-instances") and self.command == "GET":
            return 200, {
                "nfInstances": [
                    {
                        "nfServices": [
                            {"serviceName": "nudm-sdm", "fqdn": MOCK_NRF_ADDRESS},
                            {"serviceName": "nudm-uecm", "fqdn": MOCK_NRF_ADDRESS},
                        ]
                    }
                ]
            }, "application/json"

        if port == CONFIG_PORT and path == "/nudsf/v1/" and self.command == "GET":
            key = parse_qs(query).get("keys", [""])[0]
            with CONTEXTS_LOCK:
                context = CONTEXTS.get(key)
            if context is None:
                return 404, {"respCode": "NoError", "data": []}, "application/json"
            return 200, {
                "respCode": "NoError",
                "data": [{"key": key, "value": context}],
            }, "application/json"

        if port == CONFIG_PORT and path == "/nudsf/v1/" and self.command == "PUT":
            if not isinstance(body, list):
                return 400, {"detail": "Expected an array of UDSF data items"}, "application/json"
            with CONTEXTS_LOCK:
                for item in body:
                    if isinstance(item, dict) and "key" in item:
                        CONTEXTS[item["key"]] = item.get("value")
            return 201, b"", "application/json"

        if port == CONFIG_PORT and path == "/nudsf/v1/" and self.command == "DELETE":
            key = parse_qs(query).get("keys", [""])[0]
            with CONTEXTS_LOCK:
                CONTEXTS.pop(key, None)
            return 204, b"", "application/json"

        if port == NRF_PORT and path.startswith("/nudm-sdm/v2/") and path.endswith("/sms-mng-data") and self.command == "GET":
            return 200, {
                "moSmsSubscribed": True,
                "mtSmsSubscribed": True,
                "moSmsBarringAll": False,
                "moSmsBarringRoaming": False,
                "mtSmsBarringAll": False,
                "mtSmsBarringRoaming": False,
            }, "application/json"

        if port == NRF_PORT and path.startswith("/nudm-uecm/v1/") and self.command == "PUT":
            return 201, body if isinstance(body, dict) else {}, "application/json"

        if port == NRF_PORT and path.startswith("/nudm-uecm/v1/") and self.command == "DELETE":
            return 204, b"", "application/json"

        return 501, {
            "cause": "MOCK_ENDPOINT_NOT_IMPLEMENTED",
            "detail": f"Mock has no route for {self.command} {path}",
        }, "application/problem+json"

    do_GET = _handle
    do_POST = _handle
    do_PUT = _handle
    do_PATCH = _handle
    do_DELETE = _handle


def serve(port):
    server = ThreadingHTTPServer(("0.0.0.0", port), MockHandler)
    print(f"SMSF mock peers listening on 0.0.0.0:{port}", flush=True)
    server.serve_forever()


for listen_port in (CONFIG_PORT, NRF_PORT):
    threading.Thread(target=serve, args=(listen_port,), daemon=True).start()

threading.Event().wait()
