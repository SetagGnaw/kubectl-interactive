# Security

Use [GitHub's private vulnerability reporting](https://github.com/SetagGnaw/kubectl-interactive/security/advisories/new)
to contact the maintainers. Please avoid public issues for vulnerabilities.

Include the plugin version, platform, affected command, likely impact and
the smallest reproduction you can provide with fictional data. Remove real
kubeconfigs, tokens, hostnames, secrets and customer data from all attachments.

The latest release receives security fixes. Use the release checksums or
the Krew index in this repository to verify downloaded archives.

## Using the plugins

Both plugins run kubectl with your current permissions. Check the context
and namespace in command previews. Use a trusted kubeconfig and keep your
PATH limited to trusted directories.

Protect exported YAML as carefully as live cluster data. Secret values
in YAML remain sensitive after base64 encoding or cleanup with `neat`.
Avoid secrets in environment variable and command prompts.
