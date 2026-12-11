# SMSF

## Running the isolated API tests

The handler tests exercise the five SMSF API operations against local fake UDSF
and UDM peers. Separate tests capture the outbound NFCM service query and NRF
discovery request; no live NF peers are required.

This checkout uses GOPATH mode (there is no root `go.mod`). From the repository
layout shown below, the GOPATH root is `/home/cdot/VINGC_NIB` because the
repository is at `$GOPATH/src/ViNGC`. Do not run `go mod tidy` or `go mod
download` for this test.

```sh
cd /home/cdot/VINGC_NIB/src/ViNGC/smsf/SMService
export GOPATH=/home/cdot/VINGC_NIB
export GO111MODULE=off
export GOTMPDIR="$HOME/.cache/smsf-gotmp"
mkdir -p "$GOTMPDIR"
go test -count=1 -v ./server/handler
```

The repository's `vendor` directory supplies most dependencies. If Go reports
that `gopkg.in/validator.v2` is missing, but version `v2.0.1` is already in the
local module cache, expose that cached source through a temporary GOPATH entry
(this does not modify the repository or download anything):

```sh
mkdir -p "$HOME/.cache/smsf-gopath/src/gopkg.in"
if [ ! -e "$HOME/.cache/smsf-gopath/src/gopkg.in/validator.v2" ]; then
  ln -s "$HOME/go/pkg/mod/gopkg.in/validator.v2@v2.0.1" \
    "$HOME/.cache/smsf-gopath/src/gopkg.in/validator.v2"
fi
GOPATH="/home/cdot/VINGC_NIB:$HOME/.cache/smsf-gopath" \
  GO111MODULE=off GOTMPDIR="$HOME/.cache/smsf-gotmp" \
  go test -count=1 -v ./server/handler
```

If that cached directory is not present, the dependency must be supplied by
the project's build/vendor process; do not run `go mod tidy` on this
GOPATH-based checkout just to work around it. `GOTMPDIR` must be writable and
executable; use a directory under the home folder if `/tmp` is mounted `noexec`.

## Preparing a real NFCM/NRF run

The handler tests do not start SMSF or contact real peers. Before a live run,
rebuild the executable and container image so they contain the current source:

```sh
cd /home/cdot/VINGC_NIB/src/ViNGC/smsf/SMService
GOPATH=/home/cdot/VINGC_NIB:/home/cdot/.cache/smsf-gopath \
  GO111MODULE=off GOTMPDIR=/home/cdot/.cache/smsf-gotmp \
  go build -trimpath \
  -ldflags '-s -w -X main.EnableDefPlugin=true -X main.EnableCustPlugin=true -X main.EnableLoggerPlugin=true' \
  -o app/bin/SMService ./app
sudo docker build -f Docker/Dockerfile -t smsf:realtest-nfcmfix .
```

Use the base deployment and NRF deployment Compose files plus the real SMSF
override, not `test-support/smsf-mock-compose.yaml`. The real override is kept
in the Copilot session files at
`/home/cdot/.copilot/session-state/49ddee85-7ee9-4569-8e5e-99a816f9c4f0/files/smsf-real-compose.yaml`.
It enables NRF discovery. SMSF OAM is published on host port 18080 and its
SBI API is published on host port 18081. The API routes are on SBI, so use
port 18081 for the five TS 29.540 operations.

The SMSF calls the SMSF-specific NRF proxy; that proxy connects to NRF
Management/Discovery. In the current local Compose deployment, the NRF proxy
expects `/app/bin/nrfProxySmsfConfig.json`, but the checked-in Compose service
does not mount that profile. A temporary profile previously tried in this
environment was rejected by the proxy as an unsupported NF type. Supply a
valid SMSF proxy profile before expecting real NRF discovery to work. Real API
activation also needs reachable UDSF and UDM SDM/UECM services.

## Showing peer traffic during a real-peer demo

The five API routes are on SMSF's SBI listener. The service address returned
by NFCM uses port 8080 for OAM; SMSF starts the SBI listener on the next port,
8081. The real and mock Compose overrides publish both ports as host ports
18080 (OAM) and 18081 (SBI). Use 18080 only for `/health`; call SMS APIs on
18081.

First confirm peer containers and SMSF are running, using the same Compose
project/environment used to start the deployment:

```sh
docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f ../Docker/nrf-nssf-docker-compose.yaml \
  -f /path/to/smsf-real-compose.yaml ps
```

In another terminal, follow SMSF's application log:

```sh
sudo tail -F /home/coreData/ViNGC/logs/smsf/*.log
```

SMSF's application log is where startup configuration failures and peer
request errors appear. The request/response logging plugin shown in the source
logs inbound requests to SMSF, not full outbound requests to NFCM or the NRF
proxy. The NFCM and NRF proxy containers may also have their own files under
`/home/coreData/ViNGC/logs/`; inspect the relevant service logs when the peer
is reachable.

To see actual unencrypted HTTP traffic on the Docker bridge, get the SMSF
container IP and capture only its peer connections. OAM/NFCM commonly uses
port 8080; SMSF calls the NRF proxy on its SBI port 8081:

```sh
SMSF_CONTAINER=$(docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f ../Docker/nrf-nssf-docker-compose.yaml \
  -f /path/to/smsf-real-compose.yaml \
  ps -q service-enterprise1-slice1-smsf.ns-enterprise1.svc.cluster.local)
SMSF_IP=$(sudo docker inspect \
  --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' \
  "$SMSF_CONTAINER")
sudo tcpdump -i any -nn -s0 \
  -w /tmp/smsf-peer-traffic.pcap \
  "host $SMSF_IP and (tcp port 8080 or tcp port 8081)"
```

Leave capture running, then in a second terminal call the SMSF API using
synthetic subscriber data:

```sh
curl -i http://127.0.0.1:18080/health
curl -i -X PUT \
  http://127.0.0.1:18081/nsmsf-sms/v2/ue-contexts/imsi-001010000000001 \
  -H 'Content-Type: application/json' \
  -d '{"supi":"imsi-001010000000001","amfId":"123e4567-e89b-12d3-a456-426614174001","accessType":"3GPP_ACCESS"}'
```

Stop `tcpdump` with Ctrl+C. Open the capture in Wireshark and use **Follow
TCP Stream** for each SMSF-to-peer connection. If the deployment enables TLS,
packet capture will not show decrypted HTTP bodies; use peer/application logs
or an approved TLS debug setup instead. Captures and logs may contain
subscriber identifiers, tokens, or SMS payloads, so use synthetic values and
do not share raw captures externally.

For a reproducible demo where every request and response body is printed as
JSON, use the local mock stack in
[`test-support/README.md`](./test-support/README.md). It is not evidence of
real NFCM/NRF compatibility. At the time of writing, real NRF discovery still
requires the valid SMSF NRF proxy profile mentioned above.