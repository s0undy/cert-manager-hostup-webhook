#!/bin/sh
# Creates the Forgejo release for tag $1, with notes listing the commits
# since the previous tag. Needs the tag's history (fetch-depth: 0), node to
# encode JSON, and in the environment: API (the repository's API URL),
# TOKEN (write:repository), IMAGE, CHART_REPO and CHART_OCI. A release that
# already exists is left as it is, so that the job can be re-run.
set -eu

tag=$1
prev=$(git describe --tags --abbrev=0 --match 'v*' "$tag^" 2>/dev/null) ||
	prev=
range=${prev:+$prev..}$tag

notes=$(
	echo "## Changes"
	echo
	git log --no-merges --format='- %s (%h)' "$range"
	echo
	echo "## Artifacts"
	echo
	echo "- Image: \`$IMAGE:$tag\` (linux/amd64, linux/arm64), with SBOM"
	echo "  and provenance attestations"
	echo "- Helm chart: \`cert-manager-hostup-webhook\` ${tag#v} in"
	echo "  $CHART_REPO and \`$CHART_OCI/cert-manager-hostup-webhook\`"
)

resp=$(mktemp)
status=$(
	node -e 'process.stdout.write(JSON.stringify({
		tag_name: process.argv[1],
		name: process.argv[1],
		body: process.argv[2],
	}))' "$tag" "$notes" |
		curl -sS -o "$resp" -w '%{http_code}' -X POST \
			-H "Authorization: token $TOKEN" \
			-H "Content-Type: application/json" \
			--data-binary @- "$API/releases"
)
case $status in
201) echo "Created release $tag" ;;
409) echo "Release $tag already exists; left as it is" ;;
*)
	echo "Creating release $tag failed: HTTP $status" >&2
	cat "$resp" >&2
	exit 1
	;;
esac
