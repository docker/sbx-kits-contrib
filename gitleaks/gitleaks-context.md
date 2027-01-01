## Gitleaks secret scanner

The `gitleaks` CLI is installed. Use it to check for hardcoded secrets before
you commit:

    gitleaks git --staged --redact -v .   # staged changes
    gitleaks dir --redact -v .            # files on disk, tracked or not
    gitleaks git --redact -v .            # full git history

Always pass `--redact`. Without it, `-v` and report files contain the secrets
themselves.

Exit code 0 means nothing was found. Exit code 1 means secrets were found, or
the scan failed: read the output to tell which.

If it finds a real secret, stop and tell the user. Do not commit it. Removing it
from the code is not enough if it was ever committed or pushed: the user must
also revoke it. Do not silence a finding with `gitleaks:allow`,
`.gitleaksignore` or a baseline unless the user agrees it is a false positive.
