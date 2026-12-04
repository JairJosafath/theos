# hello-html (Framework)

The smallest possible web page: an `index.html` that says `hello, world`. It
exists for the end-to-end tests, which need a Container to scaffold, check and
change without a language toolchain. It brings its own check, so it needs no
Standard.

- **Supports:** `static-site`
- **Writes:** `index.html`, `README.md`, `Makefile`, and
  `.gitea/workflows/check.yaml` on Gitea Actions or (since v1.2.0, #300)
  `.github/workflows/check.yaml` on GitHub Actions, or (since v1.3.0, #296)
  `.gitlab/workflows/check.yaml` on GitLab CI, its job `check` in the `base`
  toolchain image
- **Check contract:** `make check` greps `index.html` for `hello, world`.
  `.gitea/workflows/check.yaml` runs it on a runner labelled `base` under the
  status context `check / check`, which the protected `main` requires
  (Gitea Actions' check contexts, `model.CI` in `internal/model/ci.go`).
  On GitHub the job `check` runs it in the `base` toolchain image
  (`THOPUS_CI_IMAGE_BASE`, else the factory release's pinned one, #263) and
  reports the check `check`.
- **Standard:** none needed; a Standard that also writes `Makefile` or
  `.gitea/workflows/check.yaml` conflicts with it.

## How a template works

Everything in this repository is copied into the new Container repository at the
same path, except `.thopus/`, which is input for the factory. Files ending in
`.tmpl` are rendered with Go `text/template` (missing keys are errors) and lose the
suffix. Other files, such as the workflow with its `${{ }}` expressions, are copied
byte for byte.
