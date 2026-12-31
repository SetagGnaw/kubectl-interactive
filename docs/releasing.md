# Releasing Wizard and Pick

Both plugins share a version. The [Cloud Build job](../.cloudbuild/release.yaml)
checks out a public tag, verifies its commit and runs the tests and
[GoReleaser](../.goreleaser.yml). It writes eight archives, checksums and
two Krew manifests to private storage. A maintainer publishes the verified
files using the GitHub CLI.

## Before tagging

Use a clean checkout of the reviewed `main` commit with passing checks.
Install Go, Make, GoReleaser v2, the Google Cloud CLI, GitHub CLI and Krew.
Authenticate both CLIs as a maintainer.

Set `PROJECT`, `REGION`, `BUCKET` and `BUILDER` in the shell. Use a private
bucket name without a URI prefix. Set `BUILDER` to the service account email.
Grant Logs Writer to the builder in the project. On the dedicated staging
bucket, grant Storage Object Creator and Storage Object Viewer. Cloud Build
lists the bucket before uploading. Set a short lifecycle for temporary
artifacts. The builder never receives a GitHub token.

```sh
make check
goreleaser check
git status --short
tag=v0.1.0
commit=$(git rev-parse HEAD)
git tag -a "$tag" -m "Release $tag" "$commit"
git push origin "refs/tags/$tag"
```

Choose a new semantic version for each release. Never move a published tag.

## Build and inspect

```sh
builder="projects/$PROJECT/serviceAccounts/$BUILDER"
gcloud builds submit --no-source --config=.cloudbuild/release.yaml \
  --project="$PROJECT" --region="$REGION" --service-account="$builder" \
  --substitutions="_TAG=$tag,_COMMIT=$commit,_BUCKET=$BUCKET"
```

After the build succeeds, set `BUILD_ID` to the ID from the output. Download
only that build into a new directory and verify all eight archives.

```sh
stage=$(mktemp -d)
gcloud storage cp "gs://$BUCKET/$BUILD_ID/*" "$stage/"
(cd "$stage" && shasum -a 256 -c checksums.txt)
```

Check that each manifest names the correct tag and matches its archives.
Test the host platform in an isolated Krew root using the
[local installation instructions](https://krew.sigs.k8s.io/docs/developer-guide/testing-locally/).

## Publish and update the index

Publish the archives, checksums and both manifests together. Only use
files from the verified build. Include the build ID in the release notes.

```sh
gh release create "$tag" --verify-tag --title "$tag" --generate-notes \
  --notes "Built by Google Cloud Build ($BUILD_ID)." \
  "$stage"/*.tar.gz "$stage/checksums.txt" \
  "$stage/wizard.yaml" "$stage/pick.yaml"
mkdir -p plugins
cp "$stage/wizard.yaml" "$stage/pick.yaml" plugins/
git add plugins/wizard.yaml plugins/pick.yaml
git diff --cached
```

Before pushing the index update, run Krew's validator against the public
downloads. It installs the archives in temporary directories and checks
that every supported platform includes a license.

```sh
go run sigs.k8s.io/krew/cmd/validate-krew-manifest@v0.5.0 \
  -manifest plugins/wizard.yaml
go run sigs.k8s.io/krew/cmd/validate-krew-manifest@v0.5.0 \
  -manifest plugins/pick.yaml
```

Review the [manifest generator](../internal/krew/main.go) and the staged
changes. Commit and push the index update. Follow the
[README](../README.md#install-with-krew) in a fresh Krew root to check
both downloads and version strings.
