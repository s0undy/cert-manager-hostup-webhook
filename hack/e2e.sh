#!/usr/bin/env bash
# End-to-end test: issues a Let's Encrypt staging certificate for the zone
# apex and wildcard through the webhook on a throwaway kind cluster, against
# the real Hostup API. Needs TEST_ZONE_NAME (e.g. example.com.), the API key
# Secret in testdata/hostup/secret.yaml, and docker, kind, kubectl, helm,
# curl and jq. The cluster is deleted afterwards, also on failure.
#
# Set TEST_CNAME_DOMAIN to also issue a certificate for a domain whose
# _acme-challenge is CNAMEd into the test zone; see docs/development.md.
set -euo pipefail

CERT_MANAGER_VERSION=v1.22.0
cluster=hostup-e2e
image=cert-manager-hostup-webhook:e2e
api=https://cloud.hostup.se/api/v2

: "${TEST_ZONE_NAME:?set TEST_ZONE_NAME, e.g. example.com.}"
zone=${TEST_ZONE_NAME%.}
cname_domain=${TEST_CNAME_DOMAIN:-}
cname_domain=${cname_domain%.}
secret_file=testdata/hostup/secret.yaml

cd "$(dirname "$0")/.."
for tool in docker kind kubectl helm curl jq; do
	command -v "$tool" >/dev/null || {
		echo "e2e: $tool is not installed" >&2
		exit 1
	}
done
[ -f "$secret_file" ] || {
	echo "e2e: $secret_file is missing" >&2
	exit 1
}

tmp=$(mktemp -d)
export KUBECONFIG=$tmp/kubeconfig
cleanup() {
	kind delete cluster --name "$cluster" || true
	rm -rf "$tmp"
}
trap cleanup EXIT

log() { echo "e2e: $*" >&2; }
fail() {
	log "FAIL: $*"
	exit 1
}

# wait_until <seconds> <description> <command...> retries the command every
# 5 seconds until it succeeds.
wait_until() {
	local deadline=$((SECONDS + $1)) what=$2
	shift 2
	until "$@"; do
		[ "$SECONDS" -lt "$deadline" ] || fail "timed out waiting for $what"
		sleep 5
	done
}

log "creating kind cluster $cluster"
kind create cluster --name "$cluster" --kubeconfig "$KUBECONFIG" --wait 2m

log "installing cert-manager $CERT_MANAGER_VERSION"
helm install cert-manager oci://quay.io/jetstack/charts/cert-manager \
	--version "$CERT_MANAGER_VERSION" --namespace cert-manager \
	--create-namespace --set crds.enabled=true --wait --timeout 5m

log "building and loading $image"
make build IMAGE_NAME="${image%:*}" IMAGE_TAG="${image#*:}"
kind load docker-image "$image" --name "$cluster"

log "installing the webhook"
kubectl -n cert-manager apply -f "$secret_file"
kubectl -n cert-manager create secret generic hostup-api-key-invalid \
	--from-literal=api-key=sk_live_e2e_invalid
helm install cert-manager-hostup-webhook deploy/cert-manager-hostup-webhook \
	--namespace cert-manager --wait --timeout 3m \
	--set image.repository="${image%:*}" --set image.tag="${image#*:}" \
	--set image.pullPolicy=Never \
	--set 'secretNames={hostup-api-key,hostup-api-key-invalid}'
group=$(helm get values cert-manager-hostup-webhook -n cert-manager -a \
	-o json | jq -r .groupName)

# issuer <name> <secret> [cnameStrategy]
issuer() {
	cat <<EOF
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: $1
spec:
  acme:
    server: https://acme-staging-v02.api.letsencrypt.org/directory
    privateKeySecretRef:
      name: $1-account
    solvers:
      - dns01:
          cnameStrategy: ${3:-None}
          webhook:
            groupName: $group
            solverName: hostup
            config:
              apiKeySecretRef:
                name: $2
                key: api-key
EOF
}

certificate() {
	local name=$1 issuer=$2
	shift 2
	cat <<EOF
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: $name
  namespace: default
spec:
  secretName: $name-tls
  issuerRef:
    name: $issuer
    kind: ClusterIssuer
  dnsNames:
EOF
	for n in "$@"; do
		echo "    - \"$n\""
	done
}

# issue <name> <issuer> <dnsName...> waits until the certificate is issued.
issue() {
	certificate "$@" | kubectl apply -f -
	kubectl wait --for=condition=Ready --timeout 5m "certificate/$1" || {
		kubectl describe "certificate/$1" || true
		kubectl describe challenges -A || true
		fail "certificate $1 did not become Ready"
	}
}

{
	issuer letsencrypt-staging hostup-api-key
	echo ---
	issuer letsencrypt-staging-invalid hostup-api-key-invalid
} | kubectl apply -f -
kubectl wait --for=condition=Ready --timeout 2m \
	clusterissuer/letsencrypt-staging clusterissuer/letsencrypt-staging-invalid

log "issuing a certificate for $zone and *.$zone"
issue e2e letsencrypt-staging "$zone" "*.$zone"

if [ -n "$cname_domain" ]; then
	log "issuing a certificate for $cname_domain, following its CNAME"
	issuer letsencrypt-staging-follow hostup-api-key Follow |
		kubectl apply -f -
	kubectl wait --for=condition=Ready --timeout 2m \
		clusterissuer/letsencrypt-staging-follow
	issue e2e-cname letsencrypt-staging-follow "$cname_domain"
	present=$(kubectl -n cert-manager logs \
		deploy/cert-manager-hostup-webhook |
		grep -F "Present created the TXT record" |
		grep -F "dnsName=\"$cname_domain\" zone=\"$zone.\"") ||
		fail "no record for $cname_domain was created in $zone"
	! grep -qF "fqdn=\"_acme-challenge.$cname_domain.\"" <<<"$present" ||
		fail "the CNAME at _acme-challenge.$cname_domain was not followed"
fi

no_challenges() {
	[ -z "$(kubectl get challenges -A -o name)" ]
}
wait_until 120 "the challenges to be cleaned up" no_challenges

log "checking that no _acme-challenge TXT record is left in $zone"
hostup() {
	local key
	key=$(kubectl -n cert-manager get secret hostup-api-key \
		-o jsonpath='{.data.api-key}' | base64 -d)
	printf 'Authorization: Bearer %s\n' "$key" | curl -fsS -H @- "$api$1"
}
zone_id=$(hostup "/dns-zones?name=$zone" | jq -er '.data[0].id')
leftovers=$(hostup "/dns-zones/$zone_id/records" |
	jq -r '.records[] | select(.type == "TXT")
		| select(.name | startswith("_acme-challenge")) | .name')
[ -z "$leftovers" ] || fail "records left in $zone:"$'\n'"$leftovers"

log "checking that an invalid key surfaces 401 with a requestId"
certificate e2e-invalid letsencrypt-staging-invalid "e2e-invalid.$zone" |
	kubectl apply -f -
unauthorized() {
	kubectl get challenges -A -o json | jq -e '[.items[].status.reason //
		"" | select(test("401 unauthorized.*requestId [^ )]+"))]
		| length > 0' >/dev/null
}
wait_until 180 "a Challenge reporting 401 unauthorized" unauthorized

log "checking the webhook logs"
logs=$(kubectl -n cert-manager logs deploy/cert-manager-hostup-webhook)
! grep -Eq 'sk_(live|test)' <<<"$logs" || fail "the logs contain an API key"
for msg in "Present created the TXT record" \
	"CleanUp deleted the matching TXT records" "Present failed"; do
	grep -q "$msg" <<<"$logs" || fail "the logs lack \"$msg\""
done

log "PASS"
